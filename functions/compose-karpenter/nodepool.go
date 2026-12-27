package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
)

const (
	nodeClassKind = "EC2NodeClass"
	nodeClassName = "default"
)

// nodeClass tells Karpenter which image, network and instance profile the nodes
// get.
type nodeClass struct{ noValidate }

func (nodeClass) Build(in *input) (built, error) {
	if !in.nodeClassGate.open {
		return in.nodeClassGate.closed(keyNodeClass), nil
	}
	resources, err := toComposedResources(map[resource.Name]any{
		keyNodeClass: clusterObject(in, map[string]any{
			"apiVersion": "karpenter.k8s.aws/v1",
			"kind":       nodeClassKind,
			"metadata":   map[string]any{"name": nodeClassName},
			"spec": map[string]any{
				"amiFamily":        "AL2023",
				"amiSelectorTerms": []any{map[string]any{"alias": "al2023@latest"}},
				"instanceProfile":  in.instanceProfileName,
				"subnetSelectorTerms": []any{map[string]any{"tags": map[string]any{
					"networks.aws.platform.upbound.io/network-id": in.id,
				}}},
				"securityGroupSelectorTerms": []any{map[string]any{"tags": map[string]any{
					"eks.aws.platform.upbound.io/discovery": in.id,
					"aws:eks:cluster-name":                  in.clusterName,
				}}},
				"tags": map[string]any{
					"KarpenterNodePoolName":  "default",
					"NodeType":               "default",
					"intent":                 "apps",
					"karpenter.sh/discovery": in.clusterName,
				},
			},
		}),
	})
	return built{resources: resources}, err
}

// nodePool tells Karpenter which nodes it may launch, and how many. It is
// composed at once: it fails, and is retried, until the chart has installed its
// CRD.
type nodePool struct{ noValidate }

func (nodePool) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyNodePool: clusterObject(in, map[string]any{
			"apiVersion": "karpenter.sh/v1",
			"kind":       "NodePool",
			"metadata":   map[string]any{"name": "default"},
			"spec": map[string]any{
				"disruption": map[string]any{
					"consolidateAfter":    "1m",
					"consolidationPolicy": "WhenEmptyOrUnderutilized",
				},
				"limits": map[string]any{"cpu": 1000, "memory": "500Gi"},
				"template": map[string]any{
					"metadata": map[string]any{"labels": map[string]any{"intent": "apps"}},
					"spec": map[string]any{
						"nodeClassRef": map[string]any{
							"group": "karpenter.k8s.aws",
							"kind":  nodeClassKind,
							"name":  nodeClassName,
						},
						"requirements": []any{
							requirement("karpenter.k8s.aws/instance-category", "c", "m", "r", "i", "d"),
							requirement("karpenter.k8s.aws/instance-cpu", "4", "8", "16", "32", "48", "64"),
							requirement("karpenter.sh/capacity-type", "spot", "on-demand"),
							requirement("kubernetes.io/arch", "amd64", "arm64"),
						},
					},
				},
			},
		}),
	})
	return built{resources: resources}, err
}

// requirement allows nodes whose label key has one of the values.
func requirement(key string, values ...string) map[string]any {
	return map[string]any{"key": key, "operator": "In", "values": values}
}

// clusterObject applies a manifest to the cluster.
func clusterObject(in *input, manifest map[string]any) *kubernetesv1alpha1.Object {
	return &kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Metadata:   generatedName(in.parameters),
		Spec: &kubernetesv1alpha1.ObjectSpec{
			ManagementPolicies: orphanPolicies[kubernetesv1alpha1.ObjectSpecManagementPoliciesItem](),
			ProviderConfigRef:  clusterProviderConfigRef[kubernetesv1alpha1.ObjectSpecProviderConfigRef](in.parameters),
			ForProvider:        &kubernetesv1alpha1.ObjectSpecForProvider{Manifest: &manifest},
			Watch:              ptr.To(false),
		},
	}
}
