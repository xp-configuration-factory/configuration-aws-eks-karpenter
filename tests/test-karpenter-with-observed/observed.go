package main

import "strings"

// reported are the values that the function reads from the observed resources. An empty one is missing from the status.
type reported struct {
	clusterName        string
	queueARN           string
	queueName          string
	nodeRoleARN        string
	instanceProfileARN string
	podIdentityRoleARN string
}

var allReported = reported{
	clusterName:        "my-cluster",
	queueARN:           "arn:aws:sqs:us-west-2:210987654321:my-queue",
	queueName:          "my-queue",
	nodeRoleARN:        "arn:aws:iam::123456789012:role/ka-role",
	instanceProfileARN: "arn:aws:iam::123456789012:instance-profile/ka-profile",
	podIdentityRoleARN: "arn:aws:iam::123456789012:role/controller-role",
}

// observedSources are the five resources whose status the function reads.
func observedSources(namespace string, r reported) []object {
	return []object{
		observed(namespace, "accessEntry", "eks.aws.m.upbound.io/v1beta1", "AccessEntry", "observed-access-entry", object{
			"atProvider": notEmpty(map[string]string{"clusterName": r.clusterName}),
		}),
		observed(namespace, "sqsQueue", "sqs.aws.m.upbound.io/v1beta1", "Queue", "observed-queue", object{
			"atProvider": notEmpty(map[string]string{"arn": r.queueARN, "name": r.queueName}),
		}),
		observed(namespace, "instanceNodeRole", "iam.aws.m.upbound.io/v1beta1", "Role", "observed-node-role", object{
			"atProvider": notEmpty(map[string]string{"arn": r.nodeRoleARN}),
		}),
		observed(namespace, "instanceProfile", "iam.aws.m.upbound.io/v1beta1", "InstanceProfile", "observed-instance-profile", object{
			"atProvider": notEmpty(map[string]string{"arn": r.instanceProfileARN}),
		}),
		observed(namespace, "podIdentity", platformAPIVersion, "PodIdentity", "observed-pod-identity", object{
			"podIdentity": notEmpty(map[string]string{
				"clusterName": "not-the-access-entry-s-cluster",
				"roleArn":     r.podIdentityRoleARN,
			}),
		}),
	}
}

// observedOthers are the other sixteen, of the XR with this namespace and id.
func observedOthers(namespace, id string) []object {
	others := []object{
		observed(namespace, "karpenterChart", "helm.m.crossplane.io/v1beta1", "Release", "observed-release", object{}),
		observed(namespace, "karpenterNodeClass", "kubernetes.m.crossplane.io/v1alpha1", "Object", "observed-node-class", object{}),
		observed(namespace, "karpenterNodePool", "kubernetes.m.crossplane.io/v1alpha1", "Object", "observed-node-pool", object{}),
	}
	for _, name := range []string{
		"instanceNodeRoleEKSPolicy", "InstanceNodeRoleCNIPolicy", "instanceNodeRoleECRPolicy", "instanceNodeRoleSSMPolicy",
	} {
		others = append(others, observed(namespace, name,
			"iam.aws.m.upbound.io/v1beta1", "RolePolicyAttachment", "observed-"+strings.ToLower(name), object{}))
	}
	for _, event := range []string{"HealthEvent", "InstanceRebalance", "InstanceStateChange", "SpotInterrupt"} {
		others = append(others, observed(namespace, "rule"+event,
			"cloudwatchevents.aws.m.upbound.io/v1beta1", "Rule", id+"-"+strings.ToLower(event), object{}))
	}
	return append(others, observedEventDelivery(namespace)...)
}

// observedEventDelivery are the targets and the queue policy as they were composed for the queue of allReported and the id of
// inputs.
func observedEventDelivery(namespace string) []object {
	policy := observed(namespace, "sqsQueuePolicy", "sqs.aws.m.upbound.io/v1beta1", "QueuePolicy", "observed-queue-policy", object{})
	policy["spec"] = object{"forProvider": object{"policy": queuePolicy(inputs.id)}}
	resources := []object{policy}
	for _, event := range []string{"HealthEvent", "InstanceRebalance", "InstanceStateChange", "SpotInterrupt"} {
		target := observed(namespace, "target"+event,
			"cloudwatchevents.aws.m.upbound.io/v1beta1", "Target", "observed-target-"+strings.ToLower(event), object{})
		target["spec"] = object{"forProvider": object{"arn": allReported.queueARN}}
		resources = append(resources, target)
	}
	return resources
}

// observed is a resource as the control plane has it. The renderer hands it to the function only when it has the
// annotation, a name and the XR's namespace; without them it leaves it out and says nothing. It has no condition: the
// function waits for values, not for readiness.
func observed(namespace, resourceName, apiVersion, kind, name string, status object) object {
	return object{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata": object{
			"annotations": object{resourceNameAnnotation: resourceName},
			"name":        name,
			"namespace":   namespace,
		},
		"status": status,
	}
}

// notEmpty has the fields that aren't empty.
func notEmpty(fields map[string]string) object {
	out := object{}
	for k, v := range fields {
		if v != "" {
			out[k] = v
		}
	}
	return out
}
