# AWS EKS Karpenter Configuration

This repository contains an Upbound project that installs the node autoscaler [Karpenter](https://karpenter.sh/) into an existing Amazon EKS cluster, together with the AWS resources Karpenter needs.

## Overview

The core components of a custom API in an Upbound Project include:
- **CompositeResourceDefinition (XRD):** Defines the API's structure
- **Composition(s):** Configures the Functions Pipeline
- **Embedded Function(s):** Encapsulates the Composition logic

In this configuration, the EKS Karpenter API contains:
- **A namespaced custom resource type, `Karpenter`:** Defined in [/apis/karpenters/definition.yaml](/apis/karpenters/definition.yaml)
- **Composition configuration:** Located in [/apis/karpenters/composition.yaml](/apis/karpenters/composition.yaml), it runs the embedded function
- **Embedded function:** Written in Go, it composes the resources below in [/functions/compose-karpenter/](/functions/compose-karpenter/)

A `Karpenter` creates:
- **In the cluster:** the Karpenter controller, installed from its Helm chart into the namespace `karpenter`, and a default node class (`EC2NodeClass`) and node pool (`NodePool`), both named `default`
- **In AWS:** the IAM role of the controller, the IAM role and instance profile of the nodes, the access entry that lets the nodes join the cluster, and the SQS queue and EventBridge rules that tell Karpenter about interruptions such as a Spot instance being reclaimed

## Usage

The cluster and its network come from the `EKS` and `Network` APIs of [configuration-aws-eks](https://github.com/upbound/configuration-aws-eks) and [configuration-aws-network](https://github.com/upbound/configuration-aws-network), which are installed as dependencies of this configuration. The directory [/examples/](/examples/) has a `Network`, an `EKS` and a `Karpenter` that belong together, and a `Deployment` for the EKS cluster whose pods select the nodes of the default node pool.

- **Use the same `id` everywhere.** `spec.parameters.id` has to be the `id` of the `EKS` and the `Network`. The Helm and Kubernetes `ProviderConfig`s that deploy into the cluster are named after it, and the node class finds the subnets and the security group by tags that carry it.
- **Create the `Karpenter` in the namespace of the `EKS`.** It looks there for the cluster that `clusterNameRef` or `clusterNameSelector` names, and for the two `ProviderConfig`s, which the `EKS` creates.
- **On Kubernetes 1.33 and later, add your own node class and node pool.** The default node class uses the EKS-optimized Amazon Linux 2 images, which AWS published only up to Kubernetes 1.32. On a newer cluster, including the one in [/examples/](/examples/), the default node pool can't launch nodes. The `Karpenter` API has no field for the image, so apply to the cluster an `EC2NodeClass` that selects another one, such as Amazon Linux 2023, and a `NodePool` that uses it.
- **Deleting the `Karpenter` doesn't clean up the cluster.** The Helm release, the node class, the node pool and the nodes that Karpenter launched stay. The AWS resources, including the IAM roles of the controller and the nodes, are deleted unless `managementPolicies` keeps them.

## Testing

Test the configuration using:
- `up composition render apis/karpenters/composition.yaml examples/karpenter-xr.yaml` to render the composition
- `up test run tests/*` to run composition tests
- `up test run tests/* --e2e` to run end-to-end tests

## Deployment

- Execute `up project run`
- Alternatively, install from the Upbound Marketplace:

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Configuration
metadata:
  name: configuration-aws-eks-karpenter
spec:
  package: xpkg.upbound.io/upbound/configuration-aws-eks-karpenter:v2.0.0
```

- Check [/examples/](/examples/) for example Composite Resources

## Next Steps

This repository serves as a foundational step. To enhance the configuration:
1. Create new API definitions in this repo
2. Edit existing API definitions to meet specific needs

Learn more about building APIs for managed control planes in [Upbound's documentation](https://docs.upbound.io/).
