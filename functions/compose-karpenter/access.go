package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"

	eksv1beta1 "dev.upbound.io/models/io/upbound/m/aws/eks/v1beta1"
)

// clusterAccess lets the nodes that Karpenter launches join the cluster.
type clusterAccess struct{ noValidate }

func (clusterAccess) Build(in *input) (built, error) {
	forProvider := &eksv1beta1.AccessEntrySpecForProvider{
		Region:           ptr.To(in.region),
		Type:             ptr.To("EC2_LINUX"),
		KubernetesGroups: &[]string{},
		PrincipalArnFromRoleSelector: &eksv1beta1.AccessEntrySpecForProviderPrincipalArnFromRoleSelector{
			MatchControllerRef: ptr.To(true),
			MatchLabels:        nodeRoleLabels(),
		},
	}
	// Each way to name the cluster is passed on as the XR has it, and the
	// provider decides between them.
	if ptr.Deref(in.cluster.name, "") != "" {
		forProvider.ClusterName = in.cluster.name
	}
	// The XR's reference and selector have the fields of the model's, but are
	// types of their own.
	if err := convertViaJSON(&forProvider.ClusterNameRef, in.cluster.ref); err != nil {
		return built{}, errors.Wrap(err, "cannot convert spec.parameters.clusterNameRef")
	}
	if err := convertViaJSON(&forProvider.ClusterNameSelector, in.cluster.selector); err != nil {
		return built{}, errors.Wrap(err, "cannot convert spec.parameters.clusterNameSelector")
	}

	resources, err := toComposedResources(map[resource.Name]any{
		keyAccessEntry: &eksv1beta1.AccessEntry{
			APIVersion: ptr.To(eksv1beta1.AccessEntryAPIVersioneksAwsMUpboundIoV1Beta1),
			Kind:       ptr.To(eksv1beta1.AccessEntryKindAccessEntry),
			Spec: &eksv1beta1.AccessEntrySpec{
				ManagementPolicies: policies[eksv1beta1.AccessEntrySpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  awsProviderConfigRef[eksv1beta1.AccessEntrySpecProviderConfigRef](in.parameters),
				ForProvider:        forProvider,
			},
		},
	})
	return built{resources: resources}, err
}
