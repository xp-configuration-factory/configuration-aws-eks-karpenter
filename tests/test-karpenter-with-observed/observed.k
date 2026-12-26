"""
The observed resources. The renderer hands one to the function only when it has the annotation, a
name and the XR's namespace; without them it leaves it out and says nothing. None has a condition:
the function waits for values, not for readiness.
"""

# Every value that the function reads.
allValues = {
    clusterName = "my-cluster"
    queueArn = "arn:aws:sqs:us-west-2:210987654321:my-queue"
    queueName = "my-queue"
    nodeRoleArn = "arn:aws:iam::123456789012:role/ka-role"
    instanceProfileArn = "arn:aws:iam::123456789012:instance-profile/ka-profile"
    podIdentityRoleArn = "arn:aws:iam::123456789012:role/controller-role"
}

_resource = lambda namespace: str, resourceName: str, apiVersion: str, kind: str, name: str, status {
    {
        apiVersion = apiVersion
        kind = kind
        metadata = {
            annotations = {"crossplane.io/composition-resource-name" = resourceName}
            name = name
            namespace = namespace
        }
        status = status
    }
}

# The five resources whose status the function reads. A value that `values` doesn't have is missing
# from the status.
sources = lambda namespace: str, values {
    [
        _resource(namespace, "accessEntry", "eks.aws.m.upbound.io/v1beta1", "AccessEntry", "observed-access-entry", {
            atProvider = {
                if values.clusterName:
                    clusterName = values.clusterName
            }
        })
        _resource(namespace, "sqsQueue", "sqs.aws.m.upbound.io/v1beta1", "Queue", "observed-queue", {
            atProvider = {
                if values.queueArn:
                    arn = values.queueArn
                if values.queueName:
                    name = values.queueName
            }
        })
        _resource(namespace, "instanceNodeRole", "iam.aws.m.upbound.io/v1beta1", "Role", "observed-node-role", {
            atProvider = {
                if values.nodeRoleArn:
                    arn = values.nodeRoleArn
            }
        })
        _resource(namespace, "instanceProfile", "iam.aws.m.upbound.io/v1beta1", "InstanceProfile", "observed-instance-profile", {
            atProvider = {
                if values.instanceProfileArn:
                    arn = values.instanceProfileArn
            }
        })
        _resource(namespace, "podIdentity", "aws.platform.upbound.io/v1alpha1", "PodIdentity", "observed-pod-identity", {
            podIdentity = {
                clusterName = "not-the-access-entry-s-cluster"
                if values.podIdentityRoleArn:
                    roleArn = values.podIdentityRoleArn
            }
        })
    ]
}

# The other eleven, of the XR with this namespace and id.
others = lambda namespace: str, id: str {
    [
        _resource(namespace, "karpenterChart", "helm.m.crossplane.io/v1beta1", "Release", "observed-release", {})
        _resource(namespace, "karpenterNodeClass", "kubernetes.m.crossplane.io/v1alpha1", "Object", "observed-node-class", {})
        _resource(namespace, "karpenterNodePool", "kubernetes.m.crossplane.io/v1alpha1", "Object", "observed-node-pool", {})
    ] + [
        _resource(namespace, r, "iam.aws.m.upbound.io/v1beta1", "RolePolicyAttachment", "observed-${r.lower()}", {})
        for r in ["instanceNodeRoleEKSPolicy", "InstanceNodeRoleCNIPolicy", "instanceNodeRoleECRPolicy", "instanceNodeRoleSSMPolicy"]
    ] + [
        _resource(namespace, "rule${r}", "cloudwatchevents.aws.m.upbound.io/v1beta1", "Rule", "${id}-${r.lower()}", {})
        for r in ["HealthEvent", "InstanceRebalance", "InstanceStateChange", "SpotInterrupt"]
    ]
}
