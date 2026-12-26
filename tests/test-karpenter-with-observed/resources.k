"""
What the composition renders once its resources are observed. The expectations are plain objects, not
the generated models, so that they carry no default the test doesn't show.
"""

_noExternalName = {'(annotations."crossplane.io/external-name" == null)' = True}

# The XR with a reference to each of these kinds, and to no other resource. `kinds` is sorted.
composite = lambda name: str, kinds: [str] {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "Karpenter"
        metadata.name = name
        spec.crossplane = {
            "(sort(resourceRefs[].join(' ', [apiVersion, kind])))" = kinds
        }
    }
}

# The kinds of the thirteen resources that wait for nothing, with those of the resources that do.
kinds = lambda podIdentity: bool, release: bool, nodeClass: bool {
    [
        if podIdentity: "aws.platform.upbound.io/v1alpha1 PodIdentity"
        "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
        "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
        "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
        "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
        "eks.aws.m.upbound.io/v1beta1 AccessEntry"
        if release: "helm.m.crossplane.io/v1beta1 Release"
        "iam.aws.m.upbound.io/v1beta1 InstanceProfile"
        "iam.aws.m.upbound.io/v1beta1 Role"
        "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
        "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
        "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
        "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
        if nodeClass: "kubernetes.m.crossplane.io/v1alpha1 Object"
        "kubernetes.m.crossplane.io/v1alpha1 Object"
        "sqs.aws.m.upbound.io/v1beta1 Queue"
    ]
}

# A resource that isn't observed, with the prefix of the name that Crossplane generates for it. An
# observed resource keeps its name and renders without the prefix.
named = lambda prefix: str, resource {
    resource | {metadata.generateName = "${prefix}-"}
}

# `p` has the values that the three resources have to show: id, region, providerConfigName,
# clusterName, queueName and instanceProfileName.
podIdentity = lambda p {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "PodIdentity"
        metadata = {
            annotations = {"crossplane.io/composition-resource-name" = "podIdentity"}
            **_noExternalName
        }
        spec.parameters = {
            clusterName = p.clusterName
            # It doesn't get the management policies of the XR.
            "(managementPolicies == null)" = True
            providerConfigName = p.providerConfigName
            region = p.region
            serviceAccount = {
                name = "karpenter"
                namespace = "karpenter"
            }
        }
    }
}

# interruptionQueueName is what the function sets today, although the chart reads the queue from
# another value.
release = lambda p {
    {
        apiVersion = "helm.m.crossplane.io/v1beta1"
        kind = "Release"
        metadata = {
            annotations = {
                "crossplane.io/composition-resource-name" = "karpenterChart"
                "crossplane.io/external-name" = "karpenter"
            }
        }
        spec = {
            forProvider = {
                chart = {
                    name = "karpenter"
                    repository = "oci://public.ecr.aws/karpenter"
                    version = "1.8.1"
                }
                namespace = "karpenter"
                values = {
                    "(sort(keys(@)))" = ["controller", "settings"]
                    controller = {
                        "(keys(@))" = ["env"]
                        env = [
                            {
                                name = "AWS_REGION"
                                value = p.region
                            }
                        ]
                    }
                    settings = {
                        "(sort(keys(@)))" = ["clusterName", "interruptionQueueName"]
                        clusterName = p.clusterName
                        interruptionQueueName = p.queueName
                    }
                }
                wait = True
            }
            managementPolicies = ["Create", "Observe", "Update"]
            providerConfigRef = {
                kind = "ProviderConfig"
                name = p.id
            }
        }
    }
}

nodeClass = lambda p {
    {
        apiVersion = "kubernetes.m.crossplane.io/v1alpha1"
        kind = "Object"
        metadata = {
            annotations = {"crossplane.io/composition-resource-name" = "karpenterNodeClass"}
            **_noExternalName
        }
        spec = {
            forProvider.manifest = {
                apiVersion = "karpenter.k8s.aws/v1"
                kind = "EC2NodeClass"
                metadata.name = "default"
                spec = {
                    amiFamily = "AL2"
                    amiSelectorTerms = [{alias = "al2@latest"}]
                    instanceProfile = p.instanceProfileName
                    securityGroupSelectorTerms = [
                        {
                            tags = {
                                "aws:eks:cluster-name" = p.clusterName
                                "eks.aws.platform.upbound.io/discovery" = p.id
                            }
                        }
                    ]
                    subnetSelectorTerms = [
                        {
                            tags = {
                                "networks.aws.platform.upbound.io/network-id" = p.id
                            }
                        }
                    ]
                    tags = {
                        KarpenterNodePoolName = "default"
                        NodeType = "default"
                        intent = "apps"
                        "karpenter.sh/discovery" = p.clusterName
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
}

# The node pool, as far as it differs between two XRs: tests/test-karpenter has all of it.
nodePool = lambda p {
    {
        apiVersion = "kubernetes.m.crossplane.io/v1alpha1"
        kind = "Object"
        metadata = {
            annotations = {"crossplane.io/composition-resource-name" = "karpenterNodePool"}
        }
        spec = {
            managementPolicies = ["Create", "Observe", "Update"]
            providerConfigRef = {
                kind = "ProviderConfig"
                name = p.id
            }
        }
    }
}
