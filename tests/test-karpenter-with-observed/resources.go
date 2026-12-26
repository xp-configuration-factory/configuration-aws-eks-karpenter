package main

import "slices"

const (
	platformAPIVersion     = "aws.platform.upbound.io/v1alpha1"
	resourceNameAnnotation = "crossplane.io/composition-resource-name"

	// Beside the annotations, not inside them, where it would turn off the match on the resource name.
	noExternalName = `(annotations."crossplane.io/external-name" == null)`
)

// An object is a resource, or a part of one, as a plain map: unlike the typed models it can carry an expression key.
type object = map[string]any

// values are what the composed resources have to show.
type values struct {
	id                  string
	region              string
	managementPolicies  []string // of the AWS resources
	providerConfigName  string
	clusterName         string
	queueName           string
	instanceProfileName string
}

// waiting tells which of the resources that wait for observed values are composed. eventDelivery are five: the four targets
// and the queue policy.
type waiting struct{ eventDelivery, podIdentity, release, nodeClass bool }

// composite is the XR with a reference to each of the thirteen resources that wait for nothing and to those of w, and to
// no other resource.
func composite(name string, w waiting) object {
	kinds := []string{
		"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
		"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
		"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
		"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
		"eks.aws.m.upbound.io/v1beta1 AccessEntry",
		"iam.aws.m.upbound.io/v1beta1 InstanceProfile",
		"iam.aws.m.upbound.io/v1beta1 Role",
		"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
		"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
		"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
		"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
		"kubernetes.m.crossplane.io/v1alpha1 Object",
		"sqs.aws.m.upbound.io/v1beta1 Queue",
	}
	if w.eventDelivery {
		kinds = append(kinds,
			"cloudwatchevents.aws.m.upbound.io/v1beta1 Target",
			"cloudwatchevents.aws.m.upbound.io/v1beta1 Target",
			"cloudwatchevents.aws.m.upbound.io/v1beta1 Target",
			"cloudwatchevents.aws.m.upbound.io/v1beta1 Target",
			"sqs.aws.m.upbound.io/v1beta1 QueuePolicy",
		)
	}
	if w.podIdentity {
		kinds = append(kinds, platformAPIVersion+" PodIdentity")
	}
	if w.release {
		kinds = append(kinds, "helm.m.crossplane.io/v1beta1 Release")
	}
	if w.nodeClass {
		kinds = append(kinds, "kubernetes.m.crossplane.io/v1alpha1 Object")
	}
	slices.Sort(kinds)
	return object{
		"apiVersion": platformAPIVersion,
		"kind":       "Karpenter",
		"metadata":   object{"name": name},
		"spec":       object{"crossplane": object{"(sort(resourceRefs[].join(' ', [apiVersion, kind])))": kinds}},
	}
}

// named adds the prefix of the name that Crossplane generates for a resource that isn't observed. An observed resource
// keeps its name and renders without the prefix.
func named(prefix string, resource object) object {
	resource["metadata"].(object)["generateName"] = prefix + "-"
	return resource
}

// eventDelivery is what brings the events to the queue of allReported: a target for each rule, and the policy that lets
// EventBridge send to the queue.
func eventDelivery(v values) []object {
	return []object{
		target(v, "targetHealthEvent", v.id+"-healthevent"),
		target(v, "targetInstanceRebalance", v.id+"-instancerebalance"),
		target(v, "targetInstanceStateChange", v.id+"-instancestatechange"),
		target(v, "targetSpotInterrupt", v.id+"-spotinterrupt"),
		aws(v, "sqs.aws.m.upbound.io/v1beta1", "QueuePolicy", "sqsQueuePolicy", object{
			"policy": queuePolicy(v.id),
			"queueUrlSelector": object{
				"(keys(@))":          []string{"matchControllerRef"},
				"matchControllerRef": true,
			},
			"region": v.region,
		}),
	}
}

// target has the bus and an id of its own because the provider can't create one without them.
func target(v values, resourceName, rule string) object {
	return aws(v, "cloudwatchevents.aws.m.upbound.io/v1beta1", "Target", resourceName, object{
		"arn":          allReported.queueARN,
		"eventBusName": "default",
		"region":       v.region,
		"rule":         rule,
		"targetId":     "KarpenterInterruptionQueueTarget",
	})
}

// aws is an AWS resource: each one has the management policies and the ProviderConfig of the XR.
func aws(v values, apiVersion, kind, resourceName string, forProvider object) object {
	providerConfigName := v.providerConfigName
	if providerConfigName == "" {
		providerConfigName = "default"
	}
	return object{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata": object{
			"annotations":  object{resourceNameAnnotation: resourceName},
			noExternalName: true,
		},
		"spec": object{
			"forProvider":        forProvider,
			"managementPolicies": v.managementPolicies,
			"providerConfigRef":  object{"kind": "ProviderConfig", "name": providerConfigName},
		},
	}
}

func podIdentity(v values) object {
	return object{
		"apiVersion": platformAPIVersion,
		"kind":       "PodIdentity",
		"metadata": object{
			"annotations":  object{resourceNameAnnotation: "podIdentity"},
			noExternalName: true,
		},
		"spec": object{"parameters": object{
			"clusterName": v.clusterName,
			// It doesn't get the management policies of the XR.
			"(managementPolicies == null)": true,
			"providerConfigName":           v.providerConfigName,
			"region":                       v.region,
			"serviceAccount":               object{"name": "karpenter", "namespace": "karpenter"},
		}},
	}
}

// withInlinePolicy adds the policy of the controller's role to a pod identity.
func withInlinePolicy(podIdentity object, policy string) object {
	parameters := podIdentity["spec"].(object)["parameters"].(object)
	parameters["inlinePolicy"] = []object{{"name": "default", "policy": policy}}
	return podIdentity
}

func release(v values) object {
	return object{
		"apiVersion": "helm.m.crossplane.io/v1beta1",
		"kind":       "Release",
		"metadata": object{"annotations": object{
			resourceNameAnnotation:        "karpenterChart",
			"crossplane.io/external-name": "karpenter",
		}},
		"spec": object{
			"forProvider": object{
				"chart": object{
					"name":       "karpenter",
					"repository": "oci://public.ecr.aws/karpenter",
					"version":    "1.8.1",
				},
				"namespace": "karpenter",
				"values": object{
					"(sort(keys(@)))": []string{"controller", "settings"},
					"controller": object{
						"(keys(@))": []string{"env"},
						"env":       []object{{"name": "AWS_REGION", "value": v.region}},
					},
					"settings": object{
						"(sort(keys(@)))":   []string{"clusterName", "interruptionQueue"},
						"clusterName":       v.clusterName,
						"interruptionQueue": v.queueName,
					},
				},
				"wait": true,
			},
			"managementPolicies": []string{"Create", "Observe", "Update"},
			"providerConfigRef":  object{"kind": "ProviderConfig", "name": v.id},
		},
	}
}

func nodeClass(v values) object {
	return object{
		"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
		"kind":       "Object",
		"metadata": object{
			"annotations":  object{resourceNameAnnotation: "karpenterNodeClass"},
			noExternalName: true,
		},
		"spec": object{
			"forProvider": object{"manifest": object{
				"apiVersion": "karpenter.k8s.aws/v1",
				"kind":       "EC2NodeClass",
				"metadata":   object{"name": "default"},
				"spec": object{
					"amiFamily":        "AL2",
					"amiSelectorTerms": []object{{"alias": "al2@latest"}},
					"instanceProfile":  v.instanceProfileName,
					"securityGroupSelectorTerms": []object{{"tags": object{
						"aws:eks:cluster-name":                  v.clusterName,
						"eks.aws.platform.upbound.io/discovery": v.id,
					}}},
					"subnetSelectorTerms": []object{{"tags": object{
						"networks.aws.platform.upbound.io/network-id": v.id,
					}}},
					"tags": object{
						"KarpenterNodePoolName":  "default",
						"NodeType":               "default",
						"intent":                 "apps",
						"karpenter.sh/discovery": v.clusterName,
					},
				},
			}},
			"managementPolicies": []string{"Create", "Observe", "Update"},
			"providerConfigRef":  object{"kind": "ProviderConfig", "name": v.id},
			"watch":              false,
		},
	}
}

// nodePool is the node pool as far as it differs between two XRs: tests/test-karpenter has all of it.
func nodePool(v values) object {
	return object{
		"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
		"kind":       "Object",
		"metadata":   object{"annotations": object{resourceNameAnnotation: "karpenterNodePool"}},
		"spec": object{
			"managementPolicies": []string{"Create", "Observe", "Update"},
			"providerConfigRef":  object{"kind": "ProviderConfig", "name": v.id},
		},
	}
}
