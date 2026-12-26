package main

// An object is a resource, or a part of one, as a plain map: unlike the typed models it can carry an expression key.
type object = map[string]any

// values are what the composed resources have to show.
type values struct {
	xrName             string
	id                 string
	region             string
	managementPolicies []string // of the AWS resources
	providerConfigName string   // of the AWS resources
}

// composed are the thirteen resources that wait for nothing.
func composed(v values) []object {
	return []object{
		nodeRole(v),
		policyAttachment(v, "instanceNodeRoleEKSPolicy", "arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy"),
		policyAttachment(v, "InstanceNodeRoleCNIPolicy", "arn:aws:iam::aws:policy/AmazonEKS_CNI_Policy"),
		policyAttachment(v, "instanceNodeRoleECRPolicy", "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly"),
		policyAttachment(v, "instanceNodeRoleSSMPolicy", "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"),
		aws(v, "iam.aws.m.upbound.io/v1beta1", "InstanceProfile", generated("instanceProfile", v.xrName), object{
			"roleSelector": nodeRoleSelector(),
		}),
		aws(v, "eks.aws.m.upbound.io/v1beta1", "AccessEntry", generated("accessEntry", v.xrName), object{
			"kubernetesGroups":             []string{},
			"principalArnFromRoleSelector": nodeRoleSelector(),
			"region":                       v.region,
			"type":                         "EC2_LINUX",
		}),
		aws(v, "sqs.aws.m.upbound.io/v1beta1", "Queue", generated("sqsQueue", v.xrName), object{
			"messageRetentionSeconds": 300,
			"name":                    v.id + "-karpenter-queue",
			"region":                  v.region,
		}),
		eventRule(v, "ruleHealthEvent", v.id+"-healthevent", "HealthEvent",
			`{"source": ["aws.health"], "detail-type": ["AWS Health Event"]}`),
		eventRule(v, "ruleInstanceRebalance", v.id+"-instancerebalance", "InstanceRebalance",
			`{"source": ["aws.ec2"], "detail-type": ["EC2 Instance Rebalance Recommendation"]}`),
		eventRule(v, "ruleInstanceStateChange", v.id+"-instancestatechange", "InstanceStateChange",
			`{"source": ["aws.ec2"], "detail-type": ["EC2 Instance State-change Notification"]}`),
		eventRule(v, "ruleSpotInterrupt", v.id+"-spotinterrupt", "SpotInterrupt",
			`{"source": ["aws.ec2"], "detail-type": ["EC2 Spot Instance Interruption Warning"]}`),
		nodePool(v),
	}
}

func nodeRole(v values) object {
	metadata := generated("instanceNodeRole", v.id)
	metadata["labels"] = object{"role": "karpenter"}
	return aws(v, "iam.aws.m.upbound.io/v1beta1", "Role", metadata, object{
		"assumeRolePolicy": `{"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Principal": {"Service": ["ec2.amazonaws.com"]}, "Action": ["sts:AssumeRole"]}]}`,
	})
}

// nodeRoleSelector is how the other resources find the role of the nodes.
func nodeRoleSelector() object {
	return object{"matchControllerRef": true, "matchLabels": object{"role": "karpenter"}}
}

func policyAttachment(v values, resourceName, policyARN string) object {
	return aws(v, "iam.aws.m.upbound.io/v1beta1", "RolePolicyAttachment", generated(resourceName, v.xrName), object{
		"policyArn":    policyARN,
		"roleSelector": nodeRoleSelector(),
	})
}

// eventRule has a fixed name, which is its external name too.
func eventRule(v values, resourceName, name, typeLabel, eventPattern string) object {
	return aws(v, "cloudwatchevents.aws.m.upbound.io/v1beta1", "Rule", object{
		"annotations": object{
			"crossplane.io/composition-resource-name": resourceName,
			"crossplane.io/external-name":             name,
		},
		"generateName": v.id + "-",
		"labels":       object{"type": typeLabel},
		"name":         name,
	}, object{
		"eventBusName": "default",
		"eventPattern": eventPattern,
		"region":       v.region,
	})
}

// nodePool goes into the cluster: it has neither the management policies nor the ProviderConfig of the XR.
func nodePool(v values) object {
	return object{
		"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
		"kind":       "Object",
		"metadata":   generated("karpenterNodePool", v.id),
		"spec": object{
			"forProvider": object{"manifest": object{
				"apiVersion": "karpenter.sh/v1",
				"kind":       "NodePool",
				"metadata":   object{"name": "default"},
				"spec": object{
					"disruption": object{
						"consolidateAfter":    "1m",
						"consolidationPolicy": "WhenEmptyOrUnderutilized",
					},
					"limits": object{"cpu": 1000, "memory": "500Gi"},
					"template": object{
						"metadata": object{"labels": object{"intent": "apps"}},
						"spec": object{
							"nodeClassRef": object{
								"group": "karpenter.k8s.aws",
								"kind":  "EC2NodeClass",
								"name":  "default",
							},
							"requirements": []object{
								requirement("karpenter.k8s.aws/instance-category", "c", "m", "r", "i", "d"),
								requirement("karpenter.k8s.aws/instance-cpu", "4", "8", "16", "32", "48", "64"),
								requirement("karpenter.sh/capacity-type", "spot", "on-demand"),
								requirement("kubernetes.io/arch", "amd64", "arm64"),
							},
						},
					},
				},
			}},
			"managementPolicies": []string{"Create", "Observe", "Update"},
			"providerConfigRef":  object{"kind": "ProviderConfig", "name": v.id},
			"watch":              false,
		},
	}
}

func requirement(key string, allowed ...string) object {
	return object{"key": key, "operator": "In", "values": allowed}
}

// accessEntryCluster is how the access entry names the cluster: cluster is a part of its forProvider.
func accessEntryCluster(cluster object) object {
	return object{
		"apiVersion": "eks.aws.m.upbound.io/v1beta1",
		"kind":       "AccessEntry",
		"spec":       object{"forProvider": cluster},
	}
}

// aws is an AWS resource: each one has the management policies and the ProviderConfig of the XR.
func aws(v values, apiVersion, kind string, metadata, forProvider object) object {
	return object{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata":   metadata,
		"spec": object{
			"forProvider":        forProvider,
			"managementPolicies": v.managementPolicies,
			"providerConfigRef":  object{"kind": "ProviderConfig", "name": v.providerConfigName},
		},
	}
}

// generated is the metadata of a resource whose name Crossplane generates. The expression stands beside the annotations:
// inside them it would turn off the match on the resource name.
func generated(resourceName, prefix string) object {
	return object{
		"annotations":  object{"crossplane.io/composition-resource-name": resourceName},
		"generateName": prefix + "-",
		`(annotations."crossplane.io/external-name" == null)`: true,
	}
}
