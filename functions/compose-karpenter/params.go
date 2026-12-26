package main

import (
	"strings"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

const externalNameAnnotation = "crossplane.io/external-name"

// parameters are the XR's spec.parameters. A pointer is as the XR has it: nil
// is a field it doesn't set.
type parameters struct {
	id                 string
	region             string
	managementPolicies []string // of the AWS resources, ["*"] when the XR has none
	providerConfigName *string

	cluster cluster
}

// cluster names the EKS cluster in any of three ways.
type cluster struct {
	name     *string
	ref      *platformawsv1alpha1.KarpenterSpecParametersClusterNameRef
	selector *platformawsv1alpha1.KarpenterSpecParametersClusterNameSelector
}

func parseParameters(xr *platformawsv1alpha1.Karpenter) (*parameters, error) {
	if xr.Spec == nil || xr.Spec.Parameters == nil {
		return nil, errors.New("required but not set: spec.parameters")
	}
	in := xr.Spec.Parameters
	var missing []string
	if in.ID == nil {
		missing = append(missing, "spec.parameters.id")
	}
	if in.Region == nil {
		missing = append(missing, "spec.parameters.region")
	}
	if len(missing) > 0 {
		return nil, errors.Errorf("required but not set: %s", strings.Join(missing, ", "))
	}

	p := &parameters{
		id:                 *in.ID,
		region:             *in.Region,
		providerConfigName: in.ProviderConfigName,
		cluster:            cluster{name: in.ClusterName, ref: in.ClusterNameRef, selector: in.ClusterNameSelector},
	}
	for _, m := range ptr.Deref(in.ManagementPolicies, nil) {
		p.managementPolicies = append(p.managementPolicies, string(m))
	}
	if len(p.managementPolicies) == 0 {
		p.managementPolicies = []string{"*"}
	}
	return p, nil
}

// namePrefix is the prefix of the names that Crossplane generates.
func (p *parameters) namePrefix() *string { return ptr.To(p.id + "-") }

// policies converts the management policies of the AWS resources to a model's
// enum type.
func policies[T ~string](p *parameters) *[]T { return enum[T](p.managementPolicies...) }

// orphanPolicies are the management policies of what is installed into the
// cluster. It is never deleted there.
func orphanPolicies[T ~string]() *[]T { return enum[T]("Create", "Observe", "Update") }

func enum[T ~string](values ...string) *[]T {
	out := make([]T, len(values))
	for i, v := range values {
		out[i] = T(v)
	}
	return &out
}

// A configRef is the providerConfigRef of any model.
type configRef interface {
	~struct {
		Kind *string `json:"kind,omitempty"`
		Name *string `json:"name,omitempty"`
	}
}

// awsProviderConfigRef refers to the ProviderConfig of the AWS resources.
func awsProviderConfigRef[T configRef](p *parameters) *T {
	name := ptr.Deref(p.providerConfigName, "")
	if name == "" {
		name = "default"
	}
	return &T{Kind: ptr.To("ProviderConfig"), Name: ptr.To(name)}
}

// clusterProviderConfigRef refers to the ProviderConfig, of Helm or Kubernetes,
// that deploys into the cluster. The EKS configuration names both after its id.
func clusterProviderConfigRef[T configRef](p *parameters) *T {
	return &T{Kind: ptr.To("ProviderConfig"), Name: ptr.To(p.id)}
}

// generatedName is the metadata of a resource whose name starts with the id.
func generatedName(p *parameters) *metav1.ObjectMeta {
	return &metav1.ObjectMeta{GenerateName: p.namePrefix()}
}
