package main

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

// immediate are the resources that wait for nothing.
var immediate = []resource.Name{
	"instanceNodeRole", "instanceNodeRoleEKSPolicy", "InstanceNodeRoleCNIPolicy", "instanceNodeRoleECRPolicy",
	"instanceNodeRoleSSMPolicy", "instanceProfile", "accessEntry", "sqsQueue", "ruleHealthEvent", "ruleInstanceRebalance",
	"ruleInstanceStateChange", "ruleSpotInterrupt", "karpenterNodePool",
}

// eventDeliveries are the resources that wait for the queue's ARN alone.
var eventDeliveries = []resource.Name{
	"sqsQueuePolicy", "targetHealthEvent", "targetInstanceRebalance", "targetInstanceStateChange", "targetSpotInterrupt",
}

// inCluster are the resources that are installed into the cluster. They have
// their own management policies and ProviderConfig.
var inCluster = []resource.Name{"karpenterChart", "karpenterNodeClass", "karpenterNodePool"}

func mustResource(t *testing.T, v any) *fnv1.Resource {
	t.Helper()
	bs, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return &fnv1.Resource{Resource: resource.MustStructJSON(string(bs))}
}

func xr(t *testing.T, spec map[string]any) *fnv1.Resource {
	t.Helper()
	return mustResource(t, map[string]any{
		"apiVersion": "aws.platform.upbound.io/v1alpha1",
		"kind":       "Karpenter",
		"metadata":   map[string]any{"name": "autoscaler", "namespace": "team-a"},
		"spec":       spec,
	})
}

// required are the parameters the function needs.
func required() map[string]any {
	return map[string]any{"id": "shop", "region": "eu-central-1"}
}

func with(parameters map[string]any) map[string]any {
	p := required()
	maps.Copy(p, parameters)
	return map[string]any{"parameters": p}
}

// reports are the observed resources, with every value that the function reads
// except those in without. A value is named "<resource>.<field>".
func reports(t *testing.T, without ...string) map[string]*fnv1.Resource {
	t.Helper()
	fields := func(name string, values map[string]any) map[string]any {
		for f := range values {
			if slices.Contains(without, name+"."+f) {
				delete(values, f)
			}
		}
		return values
	}
	out := map[string]*fnv1.Resource{
		"podIdentity": mustResource(t, map[string]any{"status": map[string]any{
			"podIdentity": fields("podIdentity", map[string]any{"roleArn": "arn:aws:iam::123456789012:role/controller"}),
		}}),
	}
	for name, values := range map[string]map[string]any{
		"accessEntry":      {"clusterName": "blue"},
		"sqsQueue":         {"arn": "arn:aws:sqs:eu-central-1:123456789012:queue", "name": "queue"},
		"instanceNodeRole": {"arn": "arn:aws:iam::123456789012:role/node"},
		"instanceProfile":  {"arn": "arn:aws:iam::123456789012:instance-profile/profile"},
	} {
		out[name] = mustResource(t, map[string]any{"status": map[string]any{"atProvider": fields(name, values)}})
	}
	return out
}

func run(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.RunFunctionResponse {
	t.Helper()
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func messages(rsp *fnv1.RunFunctionResponse, severity fnv1.Severity) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == severity {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

// composeXR runs the function for a complete XR.
func composeXR(t *testing.T, parameters map[string]any, observed map[string]*fnv1.Resource) (map[string]*fnv1.Resource, []string) {
	t.Helper()
	rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, with(parameters)), Resources: observed}})
	if f := messages(rsp, fnv1.Severity_SEVERITY_FATAL); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	return rsp.GetDesired().GetResources(), messages(rsp, fnv1.Severity_SEVERITY_NORMAL)
}

func sorted(names ...resource.Name) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = string(n)
	}
	slices.Sort(out)
	return out
}

func spec(r *fnv1.Resource) map[string]any {
	s, _ := r.GetResource().AsMap()["spec"].(map[string]any)
	return s
}

// Nothing is composed from an incomplete XR, and what earlier steps desire
// stays as it was.
func TestMissingParameters(t *testing.T) {
	cases := map[string]struct {
		spec map[string]any
		want string
	}{
		"Parameters": {map[string]any{}, "required but not set: spec.parameters"},
		"Everything": {
			map[string]any{"parameters": map[string]any{}},
			"required but not set: spec.parameters.id, spec.parameters.region",
		},
		"ID":     {map[string]any{"parameters": map[string]any{"region": "eu-central-1"}}, "required but not set: spec.parameters.id"},
		"Region": {map[string]any{"parameters": map[string]any{"id": "shop"}}, "required but not set: spec.parameters.region"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			earlier := &fnv1.State{Resources: map[string]*fnv1.Resource{
				"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}),
			}}
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, tc.spec), Resources: reports(t)}, Desired: earlier})
			if diff := cmp.Diff([]string{tc.want}, messages(rsp, fnv1.Severity_SEVERITY_FATAL)); diff != "" {
				t.Errorf("fatal results (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(earlier, rsp.GetDesired(), protocmp.Transform()); diff != "" {
				t.Errorf("desired state (-want +got):\n%s", diff)
			}
		})
	}
}

// Each resource is composed only while everything it is built from is reported,
// and a message says what it waits for.
func TestGates(t *testing.T) {
	cases := map[string]struct {
		without  []string
		want     []resource.Name // besides the immediate ones and, with the queue's ARN, the event deliveries
		messages []string        // after those of the event deliveries
	}{
		"EverythingReported": {
			want: []resource.Name{"podIdentity", "karpenterChart", "karpenterNodeClass"},
		},
		"NoClusterName": {
			without: []string{"accessEntry.clusterName"},
			messages: []string{
				"podIdentity is composed once accessEntry reports status.atProvider.clusterName",
				"karpenterChart is composed once accessEntry reports status.atProvider.clusterName",
				"karpenterNodeClass is composed once accessEntry reports status.atProvider.clusterName",
			},
		},
		"NoQueueARN": {
			without:  []string{"sqsQueue.arn"},
			want:     []resource.Name{"karpenterChart", "karpenterNodeClass"},
			messages: []string{"podIdentity is composed once sqsQueue reports status.atProvider.arn"},
		},
		"NoNodeRoleARN": {
			without:  []string{"instanceNodeRole.arn"},
			want:     []resource.Name{"karpenterChart", "karpenterNodeClass"},
			messages: []string{"podIdentity is composed once instanceNodeRole reports status.atProvider.arn"},
		},
		"NoQueueName": {
			without:  []string{"sqsQueue.name"},
			want:     []resource.Name{"podIdentity", "karpenterNodeClass"},
			messages: []string{"karpenterChart is composed once sqsQueue reports status.atProvider.name"},
		},
		"NoControllerRole": {
			without:  []string{"podIdentity.roleArn"},
			want:     []resource.Name{"podIdentity", "karpenterNodeClass"},
			messages: []string{"karpenterChart is composed once podIdentity reports status.podIdentity.roleArn"},
		},
		"NoInstanceProfileARN": {
			without:  []string{"instanceProfile.arn"},
			want:     []resource.Name{"podIdentity", "karpenterChart"},
			messages: []string{"karpenterNodeClass is composed once instanceProfile reports status.atProvider.arn"},
		},
		"NoARNs": {
			without: []string{"sqsQueue.arn", "instanceNodeRole.arn", "instanceProfile.arn"},
			want:    []resource.Name{"karpenterChart"},
			messages: []string{
				"podIdentity is composed once sqsQueue reports status.atProvider.arn and instanceNodeRole reports status.atProvider.arn",
				"karpenterNodeClass is composed once instanceProfile reports status.atProvider.arn",
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resources, msgs := composeXR(t, nil, reports(t, tc.without...))
			want, wantMsgs := append(slices.Clone(immediate), tc.want...), tc.messages
			if slices.Contains(tc.without, "sqsQueue.arn") {
				wantMsgs = append(waitForQueueARN(eventDeliveries...), wantMsgs...)
			} else {
				want = append(want, eventDeliveries...)
			}
			if diff := cmp.Diff(sorted(want...), slices.Sorted(maps.Keys(resources))); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(wantMsgs, msgs); diff != "" {
				t.Errorf("messages (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("NothingObserved", func(t *testing.T) {
		resources, msgs := composeXR(t, nil, nil)
		if diff := cmp.Diff(sorted(immediate...), slices.Sorted(maps.Keys(resources))); diff != "" {
			t.Errorf("composed resources (-want +got):\n%s", diff)
		}
		if len(msgs) != 8 {
			t.Errorf("messages: want one for each of the eight waiting resources, got %q", msgs)
		}
	})
}

func waitForQueueARN(names ...resource.Name) []string {
	msgs := make([]string, len(names))
	for i, n := range names {
		msgs[i] = string(n) + " is composed once sqsQueue reports status.atProvider.arn"
	}
	return msgs
}

// A target or a queue policy that exists is composed as it is while the queue
// doesn't report its ARN. One that doesn't exist waits.
func TestEventDeliveriesAreKept(t *testing.T) {
	all := composeAll(t)
	cases := map[string][]resource.Name{
		"All":        eventDeliveries,
		"PolicyOnly": {"sqsQueuePolicy"},
		"OneTarget":  {"targetSpotInterrupt"},
	}
	for name, exist := range cases {
		t.Run(name, func(t *testing.T) {
			observed := reports(t, "sqsQueue.arn")
			for _, n := range exist {
				observed[string(n)] = all[string(n)]
			}
			resources, msgs := composeXR(t, nil, observed)
			var waiting []resource.Name
			for _, n := range eventDeliveries {
				if !slices.Contains(exist, n) {
					waiting = append(waiting, n)
				}
				want := all[string(n)]
				if slices.Contains(waiting, n) {
					want = nil
				}
				if diff := cmp.Diff(want, resources[string(n)], protocmp.Transform()); diff != "" {
					t.Errorf("%s (-want +got):\n%s", n, diff)
				}
			}
			want := append(waitForQueueARN(waiting...), waitForQueueARN("podIdentity")...)
			if diff := cmp.Diff(want, msgs); diff != "" {
				t.Errorf("messages (-want +got):\n%s", diff)
			}
		})
	}
}

// composeAll are the resources when everything is reported.
func composeAll(t *testing.T) map[string]*fnv1.Resource {
	t.Helper()
	resources, _ := composeXR(t, nil, reports(t))
	return resources
}

// The XR's management policies and ProviderConfig are those of the AWS resources
// and of the PodIdentity. What is installed into the cluster has its own.
func TestPoliciesAndProviderConfigs(t *testing.T) {
	cases := map[string]struct {
		parameters         map[string]any
		managementPolicies []any
		providerConfig     string
		podIdentity        any // its providerConfigName
	}{
		"Unset": {nil, []any{"*"}, "default", nil},
		"Empty": {map[string]any{"managementPolicies": []any{}, "providerConfigName": ""}, []any{"*"}, "default", ""},
		"Set":   {map[string]any{"managementPolicies": []any{"Observe", "Create"}, "providerConfigName": "other"}, []any{"Observe", "Create"}, "other", "other"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resources, _ := composeXR(t, tc.parameters, reports(t))
			for n, r := range resources {
				if r.GetReady() != fnv1.Ready_READY_UNSPECIFIED {
					t.Errorf("%s: readiness is set, want it left to a later step", n)
				}
				if n == "podIdentity" {
					p, _ := spec(r)["parameters"].(map[string]any)
					if diff := cmp.Diff(tc.podIdentity, p["providerConfigName"]); diff != "" {
						t.Errorf("%s: providerConfigName (-want +got):\n%s", n, diff)
					}
					if diff := cmp.Diff(tc.managementPolicies, p["managementPolicies"]); diff != "" {
						t.Errorf("%s: managementPolicies (-want +got):\n%s", n, diff)
					}
					continue
				}
				policies, providerConfig := tc.managementPolicies, tc.providerConfig
				if slices.Contains(inCluster, resource.Name(n)) {
					policies, providerConfig = []any{"Create", "Observe", "Update"}, "shop"
				}
				if diff := cmp.Diff(policies, spec(r)["managementPolicies"]); diff != "" {
					t.Errorf("%s: managementPolicies (-want +got):\n%s", n, diff)
				}
				if diff := cmp.Diff(map[string]any{"kind": "ProviderConfig", "name": providerConfig}, spec(r)["providerConfigRef"]); diff != "" {
					t.Errorf("%s: providerConfigRef (-want +got):\n%s", n, diff)
				}
			}
		})
	}
}

func TestInstanceProfileName(t *testing.T) {
	cases := map[string]struct{ arn, want string }{
		"Name":           {"arn:aws:iam::123456789012:instance-profile/profile", "profile"},
		"Path":           {"arn:aws:iam::123456789012:instance-profile/a/b/profile", "a/b/profile"},
		"OtherPartition": {"arn:aws-cn:iam::123456789012:instance-profile/profile", "arn:aws-cn:iam::123456789012:instance-profile/profile"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := instanceProfileName(tc.arn); got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestAccountID(t *testing.T) {
	cases := map[string]struct{ arn, want string }{
		"Role":           {"arn:aws:iam::123456789012:role/path/node", "123456789012"},
		"OtherPartition": {"arn:aws-us-gov:iam::123456789012:role/node", "arn:aws-us-gov:iam::123456789012:role/node"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := accountID(tc.arn); got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

// The composition tests compare the whole policy byte for byte. This one shows
// that a value can't break out of its JSON string, and that a value that looks
// like a placeholder stays as it is.
func TestControllerPolicyValues(t *testing.T) {
	in := &input{
		parameters:  &parameters{region: `r"\`},
		clusterName: "${queueARN}",
		queueARN:    "<queue>&é",
		nodeRoleARN: "role",
		accountID:   "account",
	}
	got := controllerPolicy(in)
	var policy struct {
		Statement []struct {
			Sid      string
			Resource any
		}
	}
	if err := json.Unmarshal([]byte(got), &policy); err != nil {
		t.Fatalf("the policy isn't JSON: %v\n%s", err, got)
	}
	resources := map[string]any{}
	for _, s := range policy.Statement {
		resources[s.Sid] = s.Resource
	}
	want := map[string]any{
		"AllowSSMReadActions":             `arn:aws:ssm:r"\::parameter/aws/service/*`,
		"AllowInterruptionQueueActions":   "<queue>&é",
		"AllowPassingInstanceRole":        "role",
		"AllowAPIServerEndpointDiscovery": `arn:aws:eks:r"\:account:cluster/${queueARN}`,
	}
	for sid, w := range want {
		if diff := cmp.Diff(w, resources[sid]); diff != "" {
			t.Errorf("%s: Resource (-want +got):\n%s", sid, diff)
		}
	}
	if !strings.Contains(got, `"<queue>&é"`) {
		t.Errorf("a value is escaped more than JSON needs:\n%s", got)
	}
}

// The composition tests compare the whole document. This one shows that the
// rules are in the partition, the region and the account of the queue, and that
// a value can't break out of its JSON string.
func TestQueuePolicyDocument(t *testing.T) {
	cases := map[string]struct{ id, queueARN, source string }{
		"OtherPartition": {"shop", "arn:aws-cn:sqs:cn-north-1:123456789012:queue", "arn:aws-cn:events:cn-north-1:123456789012:rule/shop-healthevent"},
		"Quote":          {`a"b`, "arn:aws:sqs:eu-central-1:123456789012:queue", `arn:aws:events:eu-central-1:123456789012:rule/a"b-healthevent`},
		"NoARN":          {"shop", "queue", "rule/shop-healthevent"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := queuePolicyDocument(&input{parameters: &parameters{id: tc.id}, queueARN: tc.queueARN})
			var policy struct {
				Statement []struct {
					Resource  string
					Condition struct{ ArnEquals map[string][]string }
				}
			}
			if err := json.Unmarshal([]byte(got), &policy); err != nil {
				t.Fatalf("the policy isn't JSON: %v\n%s", err, got)
			}
			if len(policy.Statement) != 1 {
				t.Fatalf("want one statement:\n%s", got)
			}
			if r := policy.Statement[0].Resource; r != tc.queueARN {
				t.Errorf("Resource: want %q, got %q", tc.queueARN, r)
			}
			sources := policy.Statement[0].Condition.ArnEquals["aws:SourceArn"]
			if len(sources) != 4 || sources[0] != tc.source {
				t.Errorf("aws:SourceArn: want four, the first %q, got %q", tc.source, sources)
			}
		})
	}
}

// What earlier pipeline steps desire is added to, never replaced.
func TestEarlierStepsAreKept(t *testing.T) {
	rsp := run(t, &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{Composite: xr(t, with(nil))},
		Desired: &fnv1.State{
			Composite: mustResource(t, map[string]any{"status": map[string]any{"earlier": "kept"}}),
			Resources: map[string]*fnv1.Resource{"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"})},
		},
	})
	if f := messages(rsp, fnv1.Severity_SEVERITY_FATAL); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	want := sorted(append(slices.Clone(immediate), "earlier")...)
	if diff := cmp.Diff(want, slices.Sorted(maps.Keys(rsp.GetDesired().GetResources()))); diff != "" {
		t.Errorf("desired resources (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(map[string]any{"earlier": "kept"}, rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]); diff != "" {
		t.Errorf("status (-want +got):\n%s", diff)
	}
}

func TestSameResourceTwiceIsAnError(t *testing.T) {
	in := &input{parameters: &parameters{}}
	_, err := compose(in, []component{nodePool{}, nodePool{}}, nil)
	want := "more than one component builds the resource karpenterNodePool"
	if err == nil || err.Error() != want {
		t.Errorf("error: want %q, got %v", want, err)
	}
}
