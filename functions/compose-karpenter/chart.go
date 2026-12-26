package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
)

// chart installs Karpenter and its CRDs into the cluster, once its service
// account has the role.
type chart struct{ noValidate }

func (chart) Build(in *input) (built, error) {
	if !in.chartGate.open {
		return in.chartGate.closed(keyChart), nil
	}
	metadata := generatedName(in.parameters)
	metadata.Annotations = &map[string]string{externalNameAnnotation: "karpenter"}
	resources, err := toComposedResources(map[resource.Name]any{
		keyChart: &helmv1beta1.Release{
			APIVersion: ptr.To(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
			Kind:       ptr.To(helmv1beta1.ReleaseKindRelease),
			Metadata:   metadata,
			Spec: &helmv1beta1.ReleaseSpec{
				ManagementPolicies: orphanPolicies[helmv1beta1.ReleaseSpecManagementPoliciesItem](),
				ProviderConfigRef:  clusterProviderConfigRef[helmv1beta1.ReleaseSpecProviderConfigRef](in.parameters),
				ForProvider: &helmv1beta1.ReleaseSpecForProvider{
					Chart: &helmv1beta1.ReleaseSpecForProviderChart{
						Name:       ptr.To("karpenter"),
						Repository: ptr.To("oci://public.ecr.aws/karpenter"),
						Version:    ptr.To("1.8.1"),
					},
					Namespace: ptr.To(karpenterNamespace),
					Wait:      ptr.To(true),
					Values: &helmv1beta1.ReleaseSpecForProviderValues{
						"settings": map[string]any{
							"clusterName":           in.clusterName,
							"interruptionQueueName": in.queueName,
						},
						"controller": map[string]any{
							"env": []any{map[string]any{"name": "AWS_REGION", "value": in.region}},
						},
					},
				},
			},
		},
	})
	return built{resources: resources}, err
}
