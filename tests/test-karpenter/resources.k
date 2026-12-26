"""
What the composition renders while no resource is observed. The expectations are plain objects, not
the generated models, so that they carry no default the test doesn't show.
"""

_roleSelector = {
    matchControllerRef = True
    matchLabels.role = "karpenter"
}

# An AWS resource: each one has the management policies and the ProviderConfig of the XR.
_aws = lambda p, apiVersion: str, kind: str, metadata, forProvider {
    {
        apiVersion = apiVersion
        kind = kind
        metadata = metadata
        spec = {
            forProvider = forProvider
            managementPolicies = p.managementPolicies
            providerConfigRef = {
                kind = "ProviderConfig"
                name = p.providerConfigName
            }
        }
    }
}

# The metadata of a resource whose name Crossplane generates.
_generated = lambda resourceName: str, prefix: str {
    {
        annotations = {"crossplane.io/composition-resource-name" = resourceName}
        generateName = "${prefix}-"
        '(annotations."crossplane.io/external-name" == null)' = True
    }
}

_policyAttachment = lambda p, resourceName: str, policyArn: str {
    _aws(p, "iam.aws.m.upbound.io/v1beta1", "RolePolicyAttachment", _generated(resourceName, p.xrName), {
        policyArn = policyArn
        roleSelector = _roleSelector
    })
}

# The name and the external name of an event rule are fixed.
_eventRule = lambda p, resourceName: str, name: str, typeLabel: str, eventPattern: str {
    _aws(p, "cloudwatchevents.aws.m.upbound.io/v1beta1", "Rule", {
        annotations = {
            "crossplane.io/composition-resource-name" = resourceName
            "crossplane.io/external-name" = name
        }
        generateName = "${p.id}-"
        labels = {"type" = typeLabel}
        name = name
    }, {
        eventBusName = "default"
        eventPattern = eventPattern
        region = p.region
    })
}

# The thirteen resources that wait for nothing. `p` has the XR's name (xrName) and the values of
# id, region, managementPolicies and providerConfigName that the resources have to show.
composed = lambda p {
    [
        _aws(p, "iam.aws.m.upbound.io/v1beta1", "Role", _generated("instanceNodeRole", p.id) | {
            labels = {role = "karpenter"}
        }, {
            assumeRolePolicy = '{"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Principal": {"Service": ["ec2.amazonaws.com"]}, "Action": ["sts:AssumeRole"]}]}'
        })
        _policyAttachment(p, "instanceNodeRoleEKSPolicy", "arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy")
        _policyAttachment(p, "InstanceNodeRoleCNIPolicy", "arn:aws:iam::aws:policy/AmazonEKS_CNI_Policy")
        _policyAttachment(p, "instanceNodeRoleECRPolicy", "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly")
        _policyAttachment(p, "instanceNodeRoleSSMPolicy", "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore")
        _aws(p, "iam.aws.m.upbound.io/v1beta1", "InstanceProfile", _generated("instanceProfile", p.xrName), {
            roleSelector = _roleSelector
        })
        _aws(p, "eks.aws.m.upbound.io/v1beta1", "AccessEntry", _generated("accessEntry", p.xrName), {
            kubernetesGroups = []
            principalArnFromRoleSelector = _roleSelector
            region = p.region
            "type" = "EC2_LINUX"
        })
        _aws(p, "sqs.aws.m.upbound.io/v1beta1", "Queue", _generated("sqsQueue", p.xrName), {
            messageRetentionSeconds = 300
            name = "${p.id}-karpenter-queue"
            region = p.region
        })
        _eventRule(p, "ruleHealthEvent", "${p.id}-healthevent", "HealthEvent", '{"source": ["aws.health"], "detail-type": ["AWS Health Event"]}')
        _eventRule(p, "ruleInstanceRebalance", "${p.id}-instancerebalance", "InstanceRebalance", '{"source": ["aws.ec2"], "detail-type": ["EC2 Instance Rebalance Recommendation"]}')
        _eventRule(p, "ruleInstanceStateChange", "${p.id}-instancestatechange", "InstanceStateChange", '{"source": ["aws.ec2"], "detail-type": ["EC2 Instance State-change Notification"]}')
        _eventRule(p, "ruleSpotInterrupt", "${p.id}-spotinterrupt", "SpotInterrupt", '{"source": ["aws.ec2"], "detail-type": ["EC2 Spot Instance Interruption Warning"]}')
        # The node pool goes into the cluster: it has neither the management policies nor the
        # ProviderConfig of the XR.
        {
            apiVersion = "kubernetes.m.crossplane.io/v1alpha1"
            kind = "Object"
            metadata = _generated("karpenterNodePool", p.id)
            spec = {
                forProvider.manifest = {
                    apiVersion = "karpenter.sh/v1"
                    kind = "NodePool"
                    metadata.name = "default"
                    spec = {
                        disruption = {
                            consolidateAfter = "1m"
                            consolidationPolicy = "WhenEmptyOrUnderutilized"
                        }
                        limits = {
                            cpu = 1000
                            memory = "500Gi"
                        }
                        template = {
                            metadata.labels.intent = "apps"
                            spec = {
                                nodeClassRef = {
                                    group = "karpenter.k8s.aws"
                                    kind = "EC2NodeClass"
                                    name = "default"
                                }
                                requirements = [
                                    {
                                        key = "karpenter.k8s.aws/instance-category"
                                        operator = "In"
                                        values = ["c", "m", "r", "i", "d"]
                                    }
                                    {
                                        key = "karpenter.k8s.aws/instance-cpu"
                                        operator = "In"
                                        values = ["4", "8", "16", "32", "48", "64"]
                                    }
                                    {
                                        key = "karpenter.sh/capacity-type"
                                        operator = "In"
                                        values = ["spot", "on-demand"]
                                    }
                                    {
                                        key = "kubernetes.io/arch"
                                        operator = "In"
                                        values = ["amd64", "arm64"]
                                    }
                                ]
                            }
                        }
                    }
                }
                managementPolicies = ["Create", "Observe", "Update"]
                providerConfigRef = {
                    kind = "ProviderConfig"
                    name = p.id
                }
                watch = False
            }
        }
    ]
}

# How the access entry names the cluster: `cluster` is a part of its forProvider.
accessEntryCluster = lambda cluster {
    {
        apiVersion = "eks.aws.m.upbound.io/v1beta1"
        kind = "AccessEntry"
        spec.forProvider = cluster
    }
}
