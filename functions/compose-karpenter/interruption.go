package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	cloudwatcheventsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/cloudwatchevents/v1beta1"
	sqsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/sqs/v1beta1"
)

// eventBusName is the bus that AWS sends its own events to.
const eventBusName = "default"

// An interruptionEvent says that AWS is about to take a node away.
type interruptionEvent struct {
	rule, target resource.Name
	nameSuffix   string
	typeLabel    string
	pattern      string // reformatting it changes the spec of every existing rule
}

var interruptionEvents = []interruptionEvent{
	{
		rule: keyRuleHealthEvent, target: keyTargetHealthEvent,
		nameSuffix: "healthevent", typeLabel: "HealthEvent",
		pattern: `{"source": ["aws.health"], "detail-type": ["AWS Health Event"]}`,
	},
	{
		rule: keyRuleInstanceRebalance, target: keyTargetInstanceRebalance,
		nameSuffix: "instancerebalance", typeLabel: "InstanceRebalance",
		pattern: `{"source": ["aws.ec2"], "detail-type": ["EC2 Instance Rebalance Recommendation"]}`,
	},
	{
		rule: keyRuleInstanceStateChange, target: keyTargetInstanceStateChange,
		nameSuffix: "instancestatechange", typeLabel: "InstanceStateChange",
		pattern: `{"source": ["aws.ec2"], "detail-type": ["EC2 Instance State-change Notification"]}`,
	},
	{
		rule: keyRuleSpotInterrupt, target: keyTargetSpotInterrupt,
		nameSuffix: "spotinterrupt", typeLabel: "SpotInterrupt",
		pattern: `{"source": ["aws.ec2"], "detail-type": ["EC2 Spot Instance Interruption Warning"]}`,
	},
}

// ruleName is the name of the event's rule, in Kubernetes and in AWS.
func (e interruptionEvent) ruleName(p *parameters) string { return p.id + "-" + e.nameSuffix }

// interruptionQueue is the queue that Karpenter reads interruptions from, and
// the EventBridge rules that match them.
type interruptionQueue struct{ noValidate }

func (interruptionQueue) Build(in *input) (built, error) {
	models := map[resource.Name]any{keyQueue: queue(in)}
	for _, e := range interruptionEvents {
		models[e.rule] = rule(in, e)
	}
	resources, err := toComposedResources(models)
	return built{resources: resources}, err
}

func queue(in *input) *sqsv1beta1.Queue {
	return &sqsv1beta1.Queue{
		APIVersion: ptr.To(sqsv1beta1.QueueAPIVersionsqsAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(sqsv1beta1.QueueKindQueue),
		Spec: &sqsv1beta1.QueueSpec{
			ManagementPolicies: policies[sqsv1beta1.QueueSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[sqsv1beta1.QueueSpecProviderConfigRef](in.parameters),
			ForProvider: &sqsv1beta1.QueueSpecForProvider{
				Region:                  ptr.To(in.region),
				Name:                    ptr.To(in.id + "-karpenter-queue"),
				MessageRetentionSeconds: ptr.To[float32](300),
			},
		},
	}
}

func rule(in *input, e interruptionEvent) *cloudwatcheventsv1beta1.Rule {
	name := e.ruleName(in.parameters)
	return &cloudwatcheventsv1beta1.Rule{
		APIVersion: ptr.To(cloudwatcheventsv1beta1.RuleAPIVersioncloudwatcheventsAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudwatcheventsv1beta1.RuleKindRule),
		Metadata: &metav1.ObjectMeta{
			Name:         ptr.To(name),
			GenerateName: in.namePrefix(),
			Labels:       &map[string]string{"type": e.typeLabel},
			Annotations:  &map[string]string{externalNameAnnotation: name},
		},
		Spec: &cloudwatcheventsv1beta1.RuleSpec{
			ManagementPolicies: policies[cloudwatcheventsv1beta1.RuleSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[cloudwatcheventsv1beta1.RuleSpecProviderConfigRef](in.parameters),
			ForProvider: &cloudwatcheventsv1beta1.RuleSpecForProvider{
				Region:       ptr.To(in.region),
				EventBusName: ptr.To(eventBusName),
				EventPattern: ptr.To(e.pattern),
			},
		},
	}
}

// eventDelivery brings the events that the rules match to the queue: a target
// for each rule, and the policy that lets EventBridge send to the queue. Both
// name the queue's ARN, so they wait for it. Once composed they stay, whatever
// the queue reports.
type eventDelivery struct{ noValidate }

func (eventDelivery) Build(in *input) (built, error) {
	models := map[resource.Name]any{}
	var waiting []resource.Name
	policy := in.observedQueuePolicy
	if in.eventDeliveryGate.open {
		policy = queuePolicyDocument(in)
	}
	if policy == "" {
		waiting = append(waiting, keyQueuePolicy)
	} else {
		models[keyQueuePolicy] = queuePolicy(in, policy)
	}
	for _, e := range interruptionEvents {
		arn := in.observedTargetARNs[e.target]
		if in.eventDeliveryGate.open {
			arn = in.queueARN
		}
		if arn == "" {
			waiting = append(waiting, e.target)
			continue
		}
		models[e.target] = target(in, e, arn)
	}

	var b built
	for _, name := range waiting {
		b.messages = append(b.messages, in.eventDeliveryGate.closed(name).messages...)
	}
	var err error
	b.resources, err = toComposedResources(models)
	return b, err
}

// target needs the bus and an id of its own: the provider builds the identifier
// from them and can't create a target that lacks one.
func target(in *input, e interruptionEvent, queueARN string) *cloudwatcheventsv1beta1.Target {
	return &cloudwatcheventsv1beta1.Target{
		APIVersion: ptr.To(cloudwatcheventsv1beta1.TargetAPIVersioncloudwatcheventsAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudwatcheventsv1beta1.TargetKindTarget),
		Spec: &cloudwatcheventsv1beta1.TargetSpec{
			ManagementPolicies: policies[cloudwatcheventsv1beta1.TargetSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[cloudwatcheventsv1beta1.TargetSpecProviderConfigRef](in.parameters),
			ForProvider: &cloudwatcheventsv1beta1.TargetSpecForProvider{
				Region:       ptr.To(in.region),
				EventBusName: ptr.To(eventBusName),
				Rule:         ptr.To(e.ruleName(in.parameters)),
				TargetID:     ptr.To("KarpenterInterruptionQueueTarget"),
				Arn:          ptr.To(queueARN),
			},
		},
	}
}

// queuePolicy finds the queue by its owner: the XR has only one.
func queuePolicy(in *input, document string) *sqsv1beta1.QueuePolicy {
	return &sqsv1beta1.QueuePolicy{
		APIVersion: ptr.To(sqsv1beta1.QueuePolicyAPIVersionsqsAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(sqsv1beta1.QueuePolicyKindQueuePolicy),
		Spec: &sqsv1beta1.QueuePolicySpec{
			ManagementPolicies: policies[sqsv1beta1.QueuePolicySpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[sqsv1beta1.QueuePolicySpecProviderConfigRef](in.parameters),
			ForProvider: &sqsv1beta1.QueuePolicySpecForProvider{
				Region: ptr.To(in.region),
				QueueURLSelector: &sqsv1beta1.QueuePolicySpecForProviderQueueURLSelector{
					MatchControllerRef: ptr.To(true),
				},
				Policy: ptr.To(document),
			},
		},
	}
}
