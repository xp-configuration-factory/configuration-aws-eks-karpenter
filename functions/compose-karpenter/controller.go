package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

// karpenterNamespace is the namespace in the cluster that Karpenter runs in.
const karpenterNamespace = "karpenter"

// controllerIdentity gives Karpenter's service account its AWS access. The role
// may use only what the AWS resources report, so it waits for them.
type controllerIdentity struct{ noValidate }

func (controllerIdentity) Build(in *input) (built, error) {
	if !in.podIdentityGate.open {
		return in.podIdentityGate.closed(keyPodIdentity), nil
	}
	resources, err := toComposedResources(map[resource.Name]any{
		keyPodIdentity: &platformawsv1alpha1.PodIdentity{
			APIVersion: ptr.To(platformawsv1alpha1.PodIdentityAPIVersionawsPlatformUpboundIoV1Alpha1),
			Kind:       ptr.To(platformawsv1alpha1.PodIdentityKindPodIdentity),
			Spec: &platformawsv1alpha1.PodIdentitySpec{
				Parameters: &platformawsv1alpha1.PodIdentitySpecParameters{
					Region:             ptr.To(in.region),
					ManagementPolicies: policies[platformawsv1alpha1.PodIdentitySpecParametersManagementPoliciesItem](in.parameters),
					ProviderConfigName: in.providerConfigName,
					ClusterName:        ptr.To(in.clusterName),
					ServiceAccount: &platformawsv1alpha1.PodIdentitySpecParametersServiceAccount{
						Name:      ptr.To("karpenter"),
						Namespace: ptr.To(karpenterNamespace),
					},
					InlinePolicy: &[]platformawsv1alpha1.PodIdentitySpecParametersInlinePolicyItem{{
						Name:   ptr.To("default"),
						Policy: ptr.To(controllerPolicy(in)),
					}},
				},
			},
		},
	})
	return built{resources: resources}, err
}
