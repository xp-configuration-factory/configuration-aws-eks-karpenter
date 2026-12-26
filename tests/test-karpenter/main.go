// Package main generates the composition tests for a Karpenter while none of its resources is observed yet: the thirteen
// resources that are composed at once, and how every parameter reaches them.
package main

import (
	"fmt"
	"maps"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

const (
	karpenterAPIVersion = "aws.platform.upbound.io/v1alpha1"
	karpenterKind       = "Karpenter"

	exampleName = "configuration-aws-eks-karpenter"
)

// inputs has a value of its own for the XR's name and for every parameter, which is neither a default nor used by an
// example.
var inputs = values{
	xrName:             "my-xr",
	id:                 "my-id",
	region:             "eu-central-1",
	managementPolicies: []string{"Observe"},
	providerConfigName: "other",
}

func main() {
	tests := []metav1alpha1.CompositionTest{exampleTest()}
	tests = append(tests, parameterTests()...)
	tests = append(tests, clusterTests()...)
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// exampleTest renders the shipped example.
func exampleTest() metav1alpha1.CompositionTest {
	expected := []object{exampleComposite()}
	expected = append(expected, composed(values{
		xrName:             exampleName,
		id:                 exampleName,
		region:             "us-west-2",
		managementPolicies: []string{"*"},
		providerConfigName: "default",
	})...)
	expected = append(expected, accessEntryCluster(object{
		"(clusterName == null)":    true,
		"(clusterNameRef == null)": true,
		"clusterNameSelector": object{
			"(keys(@))": []string{"matchLabels"},
			"matchLabels": object{
				"(length(keys(@)))":       1,
				"crossplane.io/composite": exampleName,
			},
		},
	}))
	test := compositionTest("example-composes-thirteen-resources", expected...)
	test.Spec.XrPath = ptr.To("examples/karpenter-xr.yaml")
	return test
}

func exampleComposite() object {
	return object{
		"apiVersion": karpenterAPIVersion,
		"kind":       karpenterKind,
		"metadata":   object{"name": exampleName},
		"spec": object{
			// Every composed resource, and no other.
			"crossplane": object{"(sort(resourceRefs[].join(' ', [apiVersion, kind])))": []string{
				"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
				"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
				"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
				"cloudwatchevents.aws.m.upbound.io/v1beta1 Rule",
				"eks.aws.m.upbound.io/v1beta1 AccessEntry",
				"iam.aws.m.upbound.io/v1beta1 InstanceProfile",
				"iam.aws.m.upbound.io/v1beta1 Role",
				"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
				"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
				"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
				"iam.aws.m.upbound.io/v1beta1 RolePolicyAttachment",
				"kubernetes.m.crossplane.io/v1alpha1 Object",
				"sqs.aws.m.upbound.io/v1beta1 Queue",
			}},
			"parameters": object{
				"clusterNameSelector": object{"matchLabels": object{"crossplane.io/composite": exampleName}},
				"id":                  exampleName,
				"managementPolicies":  []string{"*"},
				"providerConfigName":  "default",
				"region":              "us-west-2",
			},
		},
	}
}

// parameterTests check every parameter on all of the resources it belongs to.
func parameterTests() []metav1alpha1.CompositionTest {
	allPolicies, defaultProviderConfig, emptyRegion := inputs, inputs, inputs
	allPolicies.managementPolicies = []string{"*"}
	defaultProviderConfig.providerConfigName = "default"
	emptyRegion.region = ""

	cases := []struct {
		name       string
		parameters object
		expected   values
	}{
		{
			name:       "every-parameter-reaches-its-resources",
			parameters: object{"managementPolicies": []string{"Observe"}, "providerConfigName": "other"},
			expected:   inputs,
		},
		{
			name:       "empty-management-policies-become-all",
			parameters: object{"managementPolicies": []string{}, "providerConfigName": "other"},
			expected:   allPolicies,
		},
		{
			name:       "empty-provider-config-name-becomes-default",
			parameters: object{"managementPolicies": []string{"Observe"}, "providerConfigName": ""},
			expected:   defaultProviderConfig,
		},
		{
			name:       "empty-region-is-passed-on",
			parameters: object{"managementPolicies": []string{"Observe"}, "providerConfigName": "other", "region": ""},
			expected:   emptyRegion,
		},
	}
	tests := make([]metav1alpha1.CompositionTest, 0, len(cases))
	for _, c := range cases {
		tests = append(tests, inlineTest(c.name, karpenter(c.parameters), composed(c.expected)...))
	}
	return tests
}

// clusterTests check what the access entry has under forProvider for each way to name the cluster.
func clusterTests() []metav1alpha1.CompositionTest {
	ref := object{
		"name":   "referenced-cluster",
		"policy": object{"resolution": "Optional", "resolve": "Always"},
	}
	selector := object{
		"matchControllerRef": false,
		"matchLabels":        object{"team": "platform", "tier": "gold"},
		"policy":             object{"resolution": "Optional", "resolve": "IfNotPresent"},
	}
	expectedRef := object{
		"(sort(keys(@)))": []string{"name", "policy"},
		"name":            "referenced-cluster",
		"policy":          object{"resolution": "Optional", "resolve": "Always"},
	}
	expectedSelector := object{
		"(sort(keys(@)))":    []string{"matchControllerRef", "matchLabels", "policy"},
		"matchControllerRef": false,
		"matchLabels":        object{"(length(keys(@)))": 2, "team": "platform", "tier": "gold"},
		"policy":             object{"resolution": "Optional", "resolve": "IfNotPresent"},
	}

	cases := []struct {
		name       string
		parameters object
		expected   object
	}{
		{
			name:       "cluster-by-name",
			parameters: object{"clusterName": "named-cluster"},
			expected: object{
				"clusterName":                   "named-cluster",
				"(clusterNameRef == null)":      true,
				"(clusterNameSelector == null)": true,
			},
		},
		{
			name:       "cluster-by-reference",
			parameters: object{"clusterNameRef": ref},
			expected: object{
				"(clusterName == null)":         true,
				"clusterNameRef":                expectedRef,
				"(clusterNameSelector == null)": true,
			},
		},
		{
			name:       "cluster-by-selector",
			parameters: object{"clusterNameSelector": selector},
			expected: object{
				"(clusterName == null)":    true,
				"(clusterNameRef == null)": true,
				"clusterNameSelector":      expectedSelector,
			},
		},
		{
			name: "cluster-by-name-reference-and-selector",
			parameters: object{
				"clusterName":         "named-cluster",
				"clusterNameRef":      ref,
				"clusterNameSelector": selector,
			},
			expected: object{
				"clusterName":         "named-cluster",
				"clusterNameRef":      expectedRef,
				"clusterNameSelector": expectedSelector,
			},
		},
		{
			name:       "no-cluster-named",
			parameters: object{},
			expected: object{
				"(contains(keys(@), 'clusterName'))":         false,
				"(contains(keys(@), 'clusterNameRef'))":      false,
				"(contains(keys(@), 'clusterNameSelector'))": false,
			},
		},
		{
			name:       "empty-cluster-name-is-left-out",
			parameters: object{"clusterName": ""},
			expected:   object{"(contains(keys(@), 'clusterName'))": false},
		},
		{
			name:       "empty-cluster-selector-stays-empty",
			parameters: object{"clusterNameSelector": object{}},
			expected: object{
				"(clusterName == null)":    true,
				"(clusterNameRef == null)": true,
				"clusterNameSelector":      object{"(length(keys(@)))": 0},
			},
		},
	}
	tests := make([]metav1alpha1.CompositionTest, 0, len(cases))
	for _, c := range cases {
		tests = append(tests, inlineTest(c.name, karpenter(c.parameters), accessEntryCluster(c.expected)))
	}
	return tests
}

// karpenter is an XR with the id and the region of inputs, unless parameters has others.
func karpenter(parameters object) object {
	all := object{"id": inputs.id, "region": inputs.region}
	maps.Copy(all, parameters)
	return object{
		"apiVersion": karpenterAPIVersion,
		"kind":       karpenterKind,
		"metadata":   object{"name": inputs.xrName, "namespace": "my-namespace"},
		"spec":       object{"parameters": all},
	}
}

// inlineTest renders xr.
func inlineTest(name string, xr object, expected ...object) metav1alpha1.CompositionTest {
	test := compositionTest(name, expected...)
	test.Spec.Xr = &xr
	return test
}

// compositionTest is a test that still lacks its XR.
func compositionTest(name string, expected ...object) metav1alpha1.CompositionTest {
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			CompositionPath: ptr.To("apis/karpenters/composition.yaml"),
			XrdPath:         ptr.To("apis/karpenters/definition.yaml"),
			AssertResources: &expected,
			TimeoutSeconds:  ptr.To(60),
			Validate:        ptr.To(false),
		},
	}
}
