// Package main generates the E2ETest for Karpenter: apply a Karpenter next to the EKS cluster it selects and the Network
// that cluster runs in, wait for the Karpenter to be Ready, delete everything. The ProviderConfig authenticates by web
// identity; the output holds no secret.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	awsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/v1beta1"
	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

const (
	// The name and the id of all three XRs. The test's cloud resources are named and tagged after it, so cleaning up after
	// an aborted run relies on it.
	xrName         = "configuration-aws-eks-karpenter"
	namespace      = "default"
	region         = "us-west-2"
	providerConfig = "default"
)

func main() {
	initResources := resourcesToItems[metav1alpha1.E2ETestSpecInitResourcesItem](
		noDefaultActivation(),
	)
	manifests := resourcesToItems[metav1alpha1.E2ETestSpecManifestsItem](
		karpenter(),
	)
	extraResources := resourcesToItems[metav1alpha1.E2ETestSpecExtraResourcesItem](
		awsProviderConfig(),
		network(),
		eks(),
	)
	test := metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("e2e-test-karpenter")},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelNone),
				},
				State:   ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				Version: ptr.To("2.5.0-up.2"),
			},
			DefaultConditions:     &[]string{"Ready"}, // condition types, never expressions
			InitResources:         &initResources,
			Manifests:             &manifests,
			ExtraResources:        &extraResources,
			SetupTimeoutSeconds:   ptr.To(600),
			TimeoutSeconds:        ptr.To(4500),
			CleanupTimeoutSeconds: ptr.To(600),
			SkipDelete:            ptr.To(false),
		},
	}
	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// noDefaultActivation switches off the default policy, which activates every managed resource type. The Karpenter then
// becomes Ready only if the policies of this package and of the configurations it depends on activate all that is composed.
func noDefaultActivation() map[string]any {
	return map[string]any{
		"apiVersion": "apiextensions.crossplane.io/v1alpha1",
		"kind":       "ManagedResourceActivationPolicy",
		"metadata":   map[string]any{"name": "default"},
		"spec":       map[string]any{"activate": []string{""}},
	}
}

// karpenter is the XR under test. It selects the cluster by the label Crossplane puts on what the EKS XR composes.
func karpenter() platformawsv1alpha1.Karpenter {
	return platformawsv1alpha1.Karpenter{
		APIVersion: ptr.To(platformawsv1alpha1.KarpenterAPIVersionawsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformawsv1alpha1.KarpenterKindKarpenter),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(xrName), Namespace: ptr.To(namespace)},
		Spec: &platformawsv1alpha1.KarpenterSpec{
			Parameters: &platformawsv1alpha1.KarpenterSpecParameters{
				ID:     ptr.To(xrName),
				Region: ptr.To(region),
				ClusterNameSelector: &platformawsv1alpha1.KarpenterSpecParametersClusterNameSelector{
					MatchLabels: &map[string]string{"crossplane.io/composite": xrName},
				},
				ManagementPolicies: &[]platformawsv1alpha1.KarpenterSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To(providerConfig),
			},
		},
	}
}

// eks is the cluster Karpenter is installed into.
func eks() platformawsv1alpha1.EKS {
	return platformawsv1alpha1.EKS{
		APIVersion: ptr.To(platformawsv1alpha1.EKSApiVersionawsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformawsv1alpha1.EKSKindEKS),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To(xrName),
			Namespace: ptr.To(namespace),
			Labels:    &map[string]string{"xeks.aws.platform.upbound.io/cluster-id": xrName},
		},
		Spec: &platformawsv1alpha1.EKSSpec{
			Parameters: &platformawsv1alpha1.EKSSpecParameters{
				ID:      ptr.To(xrName),
				Region:  ptr.To(region),
				Version: ptr.To(platformawsv1alpha1.EKSSpecParametersVersion133),
				Naming:  ptr.To(platformawsv1alpha1.EKSSpecParametersNamingGenerated),
				AccessConfig: &platformawsv1alpha1.EKSSpecParametersAccessConfig{
					AuthenticationMode:                      ptr.To(platformawsv1alpha1.EKSSpecParametersAccessConfigAuthenticationModeAPIANDCONFIGMAP),
					BootstrapClusterCreatorAdminPermissions: ptr.To(true),
				},
				Nodes: &platformawsv1alpha1.EKSSpecParametersNodes{
					Count:        ptr.To(3),
					InstanceType: ptr.To("t3.small"),
				},
				ProviderConfigName: ptr.To(providerConfig),
			},
		},
	}
}

// network is the VPC the cluster's subnets are selected from.
func network() platformawsv1alpha1.Network {
	return platformawsv1alpha1.Network{
		APIVersion: ptr.To(platformawsv1alpha1.NetworkAPIVersionawsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformawsv1alpha1.NetworkKindNetwork),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(xrName), Namespace: ptr.To(namespace)},
		Spec: &platformawsv1alpha1.NetworkSpec{
			Parameters: &platformawsv1alpha1.NetworkSpecParameters{
				ID:           ptr.To(xrName),
				Region:       ptr.To(region),
				VpcCidrBlock: ptr.To("192.168.0.0/16"),
				Subnets: &[]platformawsv1alpha1.NetworkSpecParametersSubnetsItem{
					subnet(region+"a", "192.168.0.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypepublic),
					subnet(region+"b", "192.168.64.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypepublic),
					subnet(region+"a", "192.168.128.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypeprivate),
					subnet(region+"b", "192.168.192.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypeprivate),
				},
				ManagementPolicies: &[]platformawsv1alpha1.NetworkSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To(providerConfig),
			},
		},
	}
}

func subnet(zone, cidr string, kind platformawsv1alpha1.NetworkSpecParametersSubnetsItemType) platformawsv1alpha1.NetworkSpecParametersSubnetsItem {
	return platformawsv1alpha1.NetworkSpecParametersSubnetsItem{
		AvailabilityZone: ptr.To(zone),
		CidrBlock:        ptr.To(cidr),
		Type:             ptr.To(kind),
	}
}

// awsProviderConfig authenticates the providers with the e2e role, by web identity.
func awsProviderConfig() awsv1beta1.ProviderConfig {
	return awsv1beta1.ProviderConfig{
		APIVersion: ptr.To(awsv1beta1.ProviderConfigAPIVersionawsMUpboundIoV1Beta1),
		Kind:       ptr.To(awsv1beta1.ProviderConfigKindProviderConfig),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(providerConfig), Namespace: ptr.To(namespace)},
		Spec: &awsv1beta1.ProviderConfigSpec{
			Credentials: &awsv1beta1.ProviderConfigSpecCredentials{
				Source: ptr.To(awsv1beta1.ProviderConfigSpecCredentialsSourceUpbound),
				Upbound: &awsv1beta1.ProviderConfigSpecCredentialsUpbound{
					WebIdentity: &awsv1beta1.ProviderConfigSpecCredentialsUpboundWebIdentity{
						RoleARN: ptr.To("arn:aws:iam::609897127049:role/solutions-e2e-provider-aws"),
					},
				},
			},
		},
	}
}

func resourcesToItems[T any](resources ...any) []T {
	items := make([]T, 0, len(resources))
	for _, r := range resources {
		var item T
		bs, err := json.Marshal(r)
		if err == nil {
			err = json.Unmarshal(bs, &item)
		}
		if err != nil {
			panic(fmt.Sprintf("converting item: %v", err))
		}
		items = append(items, item)
	}
	return items
}
