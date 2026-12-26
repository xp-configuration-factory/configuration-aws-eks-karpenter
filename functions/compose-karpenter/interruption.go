package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	cloudwatcheventsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/cloudwatchevents/v1beta1"
	sqsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/sqs/v1beta1"
)

// The events that say that AWS is about to take a node away. Reformatting a
// pattern changes the spec of every existing rule.
const (
	healthEventPattern         = `{"source": ["aws.health"], "detail-type": ["AWS Health Event"]}`
	instanceRebalancePattern   = `{"source": ["aws.ec2"], "detail-type": ["EC2 Instance Rebalance Recommendation"]}`
	instanceStateChangePattern = `{"source": ["aws.ec2"], "detail-type": ["EC2 Instance State-change Notification"]}`
	spotInterruptPattern       = `{"source": ["aws.ec2"], "detail-type": ["EC2 Spot Instance Interruption Warning"]}`
)

// interruptionQueue is the queue that Karpenter reads interruptions from, and
// the EventBridge rules that match them.
type interruptionQueue struct{ noValidate }

func (interruptionQueue) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyQueue:                   queue(in),
		keyRuleHealthEvent:         rule(in, "healthevent", "HealthEvent", healthEventPattern),
		keyRuleInstanceRebalance:   rule(in, "instancerebalance", "InstanceRebalance", instanceRebalancePattern),
		keyRuleInstanceStateChange: rule(in, "instancestatechange", "InstanceStateChange", instanceStateChangePattern),
		keyRuleSpotInterrupt:       rule(in, "spotinterrupt", "SpotInterrupt", spotInterruptPattern),
	})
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

// rule is named after the id, in Kubernetes and in AWS.
func rule(in *input, nameSuffix, typeLabel, eventPattern string) *cloudwatcheventsv1beta1.Rule {
	name := in.id + "-" + nameSuffix
	return &cloudwatcheventsv1beta1.Rule{
		APIVersion: ptr.To(cloudwatcheventsv1beta1.RuleAPIVersioncloudwatcheventsAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudwatcheventsv1beta1.RuleKindRule),
		Metadata: &metav1.ObjectMeta{
			Name:         ptr.To(name),
			GenerateName: in.namePrefix(),
			Labels:       &map[string]string{"type": typeLabel},
			Annotations:  &map[string]string{externalNameAnnotation: name},
		},
		Spec: &cloudwatcheventsv1beta1.RuleSpec{
			ManagementPolicies: policies[cloudwatcheventsv1beta1.RuleSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[cloudwatcheventsv1beta1.RuleSpecProviderConfigRef](in.parameters),
			ForProvider: &cloudwatcheventsv1beta1.RuleSpecForProvider{
				Region:       ptr.To(in.region),
				EventBusName: ptr.To("default"),
				EventPattern: ptr.To(eventPattern),
			},
		},
	}
}
