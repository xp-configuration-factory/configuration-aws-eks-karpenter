// Package main generates the composition tests for a Karpenter while its resources are observed: the pod identity, the
// chart and the node class, and the observed values that each of them waits for.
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
	exampleName = "configuration-aws-eks-karpenter"
	xrName      = "my-xr"
	namespace   = "my-namespace"
)

// inputs has a value of its own for every parameter, which is neither a default nor used by an example, and what the
// observed resources report.
var inputs = values{
	id:                  "my-id",
	region:              "eu-central-1",
	providerConfigName:  "other",
	clusterName:         "my-cluster",
	queueName:           "my-queue",
	instanceProfileName: "ka-profile",
}

func main() {
	tests := []metav1alpha1.CompositionTest{exampleTest(), newPodIdentityTest()}
	tests = append(tests, parameterTests()...)
	tests = append(tests, gateTests()...)
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// exampleTest renders the shipped example with all sixteen resources observed.
func exampleTest() metav1alpha1.CompositionTest {
	example := values{
		id:                  exampleName,
		region:              "us-west-2",
		providerConfigName:  "default",
		clusterName:         "my-cluster",
		queueName:           "my-queue",
		instanceProfileName: "ka-profile",
	}
	observed := append(observedSources("default", allReported), observedOthers("default", exampleName)...)
	test := compositionTest("example-all-observed-composes-sixteen-resources", observed,
		composite(exampleName, waiting{podIdentity: true, release: true, nodeClass: true}),
		podIdentity(example),
		release(example),
		nodeClass(example),
		nodePool(example),
	)
	test.Spec.XrPath = ptr.To("examples/karpenter-xr.yaml")
	return test
}

// newPodIdentityTest is the first render after the AWS resources report their values: the pod identity is new.
func newPodIdentityTest() metav1alpha1.CompositionTest {
	var observed []object
	for _, r := range observedSources(namespace, allReported) {
		if r["kind"] != "PodIdentity" {
			observed = append(observed, r)
		}
	}
	return inlineTest("pod-identity-not-observed-composes-no-release", karpenter(nil), observed,
		composite(xrName, waiting{podIdentity: true, nodeClass: true}),
		named(xrName, podIdentity(inputs)),
		named(inputs.id, nodeClass(inputs)),
	)
}

// parameterTests check every parameter on the three resources that wait for observed values, and on the node pool.
func parameterTests() []metav1alpha1.CompositionTest {
	emptyProviderConfig, emptyRegion := inputs, inputs
	emptyProviderConfig.providerConfigName = ""
	emptyRegion.region = ""

	cases := []struct {
		name       string
		parameters object
		expected   values
		// Whether the pod identity has controllerPolicy, which is for the region of inputs.
		controllerPolicy bool
	}{
		{
			name:             "every-parameter-reaches-the-waiting-resources",
			expected:         inputs,
			controllerPolicy: true,
		},
		{
			name:             "empty-provider-config-name-stays-empty-on-the-pod-identity",
			parameters:       object{"providerConfigName": ""},
			expected:         emptyProviderConfig,
			controllerPolicy: true,
		},
		{
			name:       "empty-region-reaches-the-waiting-resources",
			parameters: object{"region": ""},
			expected:   emptyRegion,
		},
	}
	tests := make([]metav1alpha1.CompositionTest, 0, len(cases))
	for _, c := range cases {
		identity := podIdentity(c.expected)
		if c.controllerPolicy {
			identity = withInlinePolicy(identity, controllerPolicy)
		}
		tests = append(tests, inlineTest(c.name, karpenter(c.parameters), observedSources(namespace, allReported),
			identity,
			named(inputs.id, release(c.expected)),
			named(inputs.id, nodeClass(c.expected)),
			named(inputs.id, nodePool(c.expected)),
		))
	}
	return tests
}

// gateTests check what is composed while one of the observed values is missing.
func gateTests() []metav1alpha1.CompositionTest {
	cases := []struct {
		name     string
		remove   func(*reported)
		composed waiting
	}{
		{
			name:   "without-access-entry-cluster-name",
			remove: func(r *reported) { r.clusterName = "" },
		},
		{
			name:     "without-queue-arn",
			remove:   func(r *reported) { r.queueARN = "" },
			composed: waiting{release: true, nodeClass: true},
		},
		{
			name:     "without-node-role-arn",
			remove:   func(r *reported) { r.nodeRoleARN = "" },
			composed: waiting{release: true, nodeClass: true},
		},
		{
			name:     "without-queue-name",
			remove:   func(r *reported) { r.queueName = "" },
			composed: waiting{podIdentity: true, nodeClass: true},
		},
		{
			name:     "without-pod-identity-role-arn",
			remove:   func(r *reported) { r.podIdentityRoleARN = "" },
			composed: waiting{podIdentity: true, nodeClass: true},
		},
		{
			name:     "without-instance-profile-arn",
			remove:   func(r *reported) { r.instanceProfileARN = "" },
			composed: waiting{podIdentity: true, release: true},
		},
	}
	tests := make([]metav1alpha1.CompositionTest, 0, len(cases))
	for _, c := range cases {
		r := allReported
		c.remove(&r)
		expected := []object{composite(xrName, c.composed)}
		if c.composed.podIdentity {
			expected = append(expected, podIdentity(inputs))
		}
		if c.composed.release {
			expected = append(expected, release(inputs))
		}
		if c.composed.nodeClass {
			expected = append(expected, nodeClass(inputs))
		}
		expected = append(expected, nodePool(inputs))
		tests = append(tests, inlineTest(c.name, karpenter(nil), observedSources(namespace, r), expected...))
	}
	return tests
}

// karpenter is an XR with the parameters of inputs, unless parameters has others. The cluster it names isn't the one that
// the access entry reports.
func karpenter(parameters object) object {
	all := object{
		"clusterName":        "named-by-the-xr",
		"id":                 inputs.id,
		"managementPolicies": []string{"Observe"},
		"providerConfigName": inputs.providerConfigName,
		"region":             inputs.region,
	}
	maps.Copy(all, parameters)
	return object{
		"apiVersion": platformAPIVersion,
		"kind":       "Karpenter",
		"metadata":   object{"name": xrName, "namespace": namespace},
		"spec":       object{"parameters": all},
	}
}

// inlineTest renders xr.
func inlineTest(name string, xr object, observed []object, expected ...object) metav1alpha1.CompositionTest {
	test := compositionTest(name, observed, expected...)
	test.Spec.Xr = &xr
	return test
}

// compositionTest is a test that still lacks its XR.
func compositionTest(name string, observed []object, expected ...object) metav1alpha1.CompositionTest {
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			CompositionPath:   ptr.To("apis/karpenters/composition.yaml"),
			XrdPath:           ptr.To("apis/karpenters/definition.yaml"),
			ObservedResources: &observed,
			AssertResources:   &expected,
			TimeoutSeconds:    ptr.To(60),
			Validate:          ptr.To(false),
		},
	}
}
