"""
The Karpenter composition while none of its resources is observed yet: the thirteen resources that
are composed at once, and how every parameter reaches them.
"""

import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import resources

_baseSpec = {
    compositionPath = "apis/karpenters/composition.yaml"
    xrdPath = "apis/karpenters/definition.yaml"
    timeoutSeconds = 60
    validate = False
}

# The XR, its namespace and every parameter have a value of their own, which is neither a default nor
# used by an example.
_inputs = {
    xrName = "my-xr"
    id = "my-id"
    region = "eu-central-1"
    managementPolicies = ["Observe"]
    providerConfigName = "other"
}

_karpenter = lambda parameters {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "Karpenter"
        metadata = {
            name = _inputs.xrName
            namespace = "my-namespace"
        }
        spec.parameters = {
            id = _inputs.id
            region = _inputs.region
            **parameters
        }
    }
}

_exampleTest = metav1alpha1.CompositionTest {
    metadata.name = "example-composes-thirteen-resources"
    spec = {
        **_baseSpec
        xrPath = "examples/karpenter-xr.yaml"
        assertResources = [
            {
                apiVersion = "aws.platform.upbound.io/v1alpha1"
                kind = "Karpenter"
                metadata.name = "configuration-aws-eks-karpenter"
                spec = {
                    # Every composed resource, and no other.
                    crossplane = {
                        "(sort(resourceRefs[].join(' ', [apiVersion, kind])))" = [
                            "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
                            "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
                            "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
                            "cloudwatchevents.aws.m.upbound.io/v1beta1 Rule"
                            "eks.aws.m.upbound.io/v1beta1 AccessEntry"
                            "iam.aws.m.upbound.io/v1beta1 InstanceProfile"
                            "iam.aws.m.upbound.io/v1beta1 Role"
                            "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
                            "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
                            "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
                            "iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment"
                            "kubernetes.m.crossplane.io/v1alpha1 Object"
                            "sqs.aws.m.upbound.io/v1beta1 Queue"
                        ]
                    }
                    parameters = {
                        clusterNameSelector.matchLabels = {
                            "crossplane.io/composite" = "configuration-aws-eks-karpenter"
                        }
                        id = "configuration-aws-eks-karpenter"
                        managementPolicies = ["*"]
                        providerConfigName = "default"
                        region = "us-west-2"
                    }
                }
            }
        ] + resources.composed({
            xrName = "configuration-aws-eks-karpenter"
            id = "configuration-aws-eks-karpenter"
            region = "us-west-2"
            managementPolicies = ["*"]
            providerConfigName = "default"
        }) + [
            resources.accessEntryCluster({
                "(clusterName == null)" = True
                "(clusterNameRef == null)" = True
                clusterNameSelector = {
                    "(keys(@))" = ["matchLabels"]
                    matchLabels = {
                        "(length(keys(@)))" = 1
                        "crossplane.io/composite" = "configuration-aws-eks-karpenter"
                    }
                }
            })
        ]
    }
}

# Every parameter on all of the resources it belongs to, one test per entry. `expected` is what
# differs from the inputs.
_parameterCases = [
    {
        name = "every-parameter-reaches-its-resources"
        parameters = {
            managementPolicies = ["Observe"]
            providerConfigName = "other"
        }
        expected = {}
    }
    {
        name = "empty-management-policies-become-all"
        parameters = {
            managementPolicies = []
            providerConfigName = "other"
        }
        expected = {managementPolicies = ["*"]}
    }
    {
        name = "empty-provider-config-name-becomes-default"
        parameters = {
            managementPolicies = ["Observe"]
            providerConfigName = ""
        }
        expected = {providerConfigName = "default"}
    }
    {
        name = "empty-region-is-passed-on"
        parameters = {
            managementPolicies = ["Observe"]
            providerConfigName = "other"
            region = ""
        }
        expected = {region = ""}
    }
]

_parameterTests = [
    metav1alpha1.CompositionTest {
        metadata.name = c.name
        spec = {
            **_baseSpec
            xr = _karpenter(c.parameters)
            assertResources = resources.composed({**_inputs, **c.expected})
        }
    } for c in _parameterCases
]

# The ways to name the cluster, and what the access entry has under forProvider for each.
_clusterNameRef = {
    name = "referenced-cluster"
    policy = {
        resolution = "Optional"
        resolve = "Always"
    }
}
_clusterNameSelector = {
    matchControllerRef = False
    matchLabels = {
        team = "platform"
        tier = "gold"
    }
    policy = {
        resolution = "Optional"
        resolve = "IfNotPresent"
    }
}
_expectedClusterNameRef = {
    "(sort(keys(@)))" = ["name", "policy"]
    name = "referenced-cluster"
    policy = {
        resolution = "Optional"
        resolve = "Always"
    }
}
_expectedClusterNameSelector = {
    "(sort(keys(@)))" = ["matchControllerRef", "matchLabels", "policy"]
    matchControllerRef = False
    matchLabels = {
        "(length(keys(@)))" = 2
        team = "platform"
        tier = "gold"
    }
    policy = {
        resolution = "Optional"
        resolve = "IfNotPresent"
    }
}

_clusterCases = [
    {
        name = "cluster-by-name"
        parameters = {clusterName = "named-cluster"}
        expected = {
            clusterName = "named-cluster"
            "(clusterNameRef == null)" = True
            "(clusterNameSelector == null)" = True
        }
    }
    {
        name = "cluster-by-reference"
        parameters = {clusterNameRef = _clusterNameRef}
        expected = {
            "(clusterName == null)" = True
            clusterNameRef = _expectedClusterNameRef
            "(clusterNameSelector == null)" = True
        }
    }
    {
        name = "cluster-by-selector"
        parameters = {clusterNameSelector = _clusterNameSelector}
        expected = {
            "(clusterName == null)" = True
            "(clusterNameRef == null)" = True
            clusterNameSelector = _expectedClusterNameSelector
        }
    }
    {
        name = "cluster-by-name-reference-and-selector"
        parameters = {
            clusterName = "named-cluster"
            clusterNameRef = _clusterNameRef
            clusterNameSelector = _clusterNameSelector
        }
        expected = {
            clusterName = "named-cluster"
            clusterNameRef = _expectedClusterNameRef
            clusterNameSelector = _expectedClusterNameSelector
        }
    }
    {
        name = "no-cluster-named"
        parameters = {}
        expected = {
            "(contains(keys(@), 'clusterName'))" = False
            "(contains(keys(@), 'clusterNameRef'))" = False
            "(contains(keys(@), 'clusterNameSelector'))" = False
        }
    }
    {
        name = "empty-cluster-name-is-left-out"
        parameters = {clusterName = ""}
        expected = {"(contains(keys(@), 'clusterName'))" = False}
    }
    {
        name = "empty-cluster-selector-stays-empty"
        parameters = {clusterNameSelector = {}}
        expected = {
            "(clusterName == null)" = True
            "(clusterNameRef == null)" = True
            clusterNameSelector = {"(length(keys(@)))" = 0}
        }
    }
]

_clusterTests = [
    metav1alpha1.CompositionTest {
        metadata.name = c.name
        spec = {
            **_baseSpec
            xr = _karpenter(c.parameters)
            assertResources = [resources.accessEntryCluster(c.expected)]
        }
    } for c in _clusterCases
]

items = [_exampleTest] + _parameterTests + _clusterTests
