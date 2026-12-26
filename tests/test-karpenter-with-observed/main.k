"""
The Karpenter composition while its resources are observed: the pod identity, the chart and the node
class, and the observed values that each of them waits for.
"""

import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import observed
import policy
import resources

_baseSpec = {
    compositionPath = "apis/karpenters/composition.yaml"
    xrdPath = "apis/karpenters/definition.yaml"
    timeoutSeconds = 60
    validate = False
}

_exampleName = "configuration-aws-eks-karpenter"
_example = {
    id = _exampleName
    region = "us-west-2"
    providerConfigName = "default"
    clusterName = "my-cluster"
    queueName = "my-queue"
    instanceProfileName = "ka-profile"
}

# The XR, its namespace and every parameter have a value of their own, which is neither a default nor
# used by an example. The cluster that the XR names isn't the one that is observed.
_xrName = "my-xr"
_namespace = "my-namespace"
_inputs = {
    id = "my-id"
    region = "eu-central-1"
    providerConfigName = "other"
    clusterName = "my-cluster"
    queueName = "my-queue"
    instanceProfileName = "ka-profile"
}

_karpenter = lambda parameters {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "Karpenter"
        metadata = {
            name = _xrName
            namespace = _namespace
        }
        spec.parameters = {
            clusterName = "named-by-the-xr"
            id = _inputs.id
            managementPolicies = ["Observe"]
            providerConfigName = _inputs.providerConfigName
            region = _inputs.region
            **parameters
        }
    }
}

_controllerRole = {
    spec.parameters.inlinePolicy = [
        {
            name = "default"
            policy = policy.controllerPolicy
        }
    ]
}

_exampleTest = metav1alpha1.CompositionTest {
    metadata.name = "example-all-observed-composes-sixteen-resources"
    spec = {
        **_baseSpec
        xrPath = "examples/karpenter-xr.yaml"
        observedResources = observed.sources("default", observed.allValues) + observed.others("default", _exampleName)
        assertResources = [
            resources.composite(_exampleName, resources.kinds(True, True, True))
            resources.podIdentity(_example)
            resources.release(_example)
            resources.nodeClass(_example)
            resources.nodePool(_example)
        ]
    }
}

# The first render after the values of the AWS resources are there: the pod identity is new.
_newPodIdentityTest = metav1alpha1.CompositionTest {
    metadata.name = "pod-identity-not-observed-composes-no-release"
    spec = {
        **_baseSpec
        xr = _karpenter({})
        observedResources = [
            r for r in observed.sources(_namespace, observed.allValues) if r.kind != "PodIdentity"
        ]
        assertResources = [
            resources.composite(_xrName, resources.kinds(True, False, True))
            resources.named(_xrName, resources.podIdentity(_inputs))
            resources.named(_inputs.id, resources.nodeClass(_inputs))
        ]
    }
}

# Every parameter on the three resources that wait for observed values, and on the node pool, one test per entry.
# `expected` is what differs from the inputs.
_parameterCases = [
    {
        name = "every-parameter-reaches-the-waiting-resources"
        parameters = {}
        expected = {}
        controllerRole = _controllerRole
    }
    {
        name = "empty-provider-config-name-stays-empty-on-the-pod-identity"
        parameters = {providerConfigName = ""}
        expected = {providerConfigName = ""}
        controllerRole = _controllerRole
    }
    {
        name = "empty-region-reaches-the-waiting-resources"
        parameters = {region = ""}
        expected = {region = ""}
        controllerRole = {}
    }
]

_parameterTests = [
    metav1alpha1.CompositionTest {
        metadata.name = c.name
        spec = {
            **_baseSpec
            xr = _karpenter(c.parameters)
            observedResources = observed.sources(_namespace, observed.allValues)
            assertResources = [
                resources.podIdentity({**_inputs, **c.expected}) | c.controllerRole
                resources.named(_inputs.id, resources.release({**_inputs, **c.expected}))
                resources.named(_inputs.id, resources.nodeClass({**_inputs, **c.expected}))
                resources.named(_inputs.id, resources.nodePool({**_inputs, **c.expected}))
            ]
        }
    } for c in _parameterCases
]

# What is composed while one of the observed values is missing.
_gateCases = [
    {name = "without-access-entry-cluster-name", missing = "clusterName", podIdentity = False, release = False, nodeClass = False}
    {name = "without-queue-arn", missing = "queueArn", podIdentity = False, release = True, nodeClass = True}
    {name = "without-node-role-arn", missing = "nodeRoleArn", podIdentity = False, release = True, nodeClass = True}
    {name = "without-queue-name", missing = "queueName", podIdentity = True, release = False, nodeClass = True}
    {name = "without-pod-identity-role-arn", missing = "podIdentityRoleArn", podIdentity = True, release = False, nodeClass = True}
    {name = "without-instance-profile-arn", missing = "instanceProfileArn", podIdentity = True, release = True, nodeClass = False}
]

_gateTests = [
    metav1alpha1.CompositionTest {
        metadata.name = c.name
        spec = {
            **_baseSpec
            xr = _karpenter({})
            observedResources = observed.sources(_namespace, {
                k: v for k, v in observed.allValues if k != c.missing
            })
            assertResources = [
                resources.composite(_xrName, resources.kinds(c.podIdentity, c.release, c.nodeClass))
                if c.podIdentity: resources.podIdentity(_inputs)
                if c.release: resources.release(_inputs)
                if c.nodeClass: resources.nodeClass(_inputs)
                resources.nodePool(_inputs)
            ]
        }
    } for c in _gateCases
]

items = [_exampleTest, _newPodIdentityTest] + _parameterTests + _gateTests
