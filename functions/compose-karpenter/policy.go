package main

import (
	"bytes"
	"encoding/json"
	"strings"
)

// controllerStatements are the statements of the controller's IAM policy, which
// belongs to the version of the chart. Reformatting one changes the policy of
// every existing role.
var controllerStatements = []string{
	`{"Sid": "AllowScopedEC2InstanceActions", "Effect": "Allow", "Resource": ["arn:aws:ec2:${region}::image/*", "arn:aws:ec2:${region}::snapshot/*", "arn:aws:ec2:${region}:*:spot-instances-request/*", "arn:aws:ec2:${region}:*:security-group/*", "arn:aws:ec2:${region}:*:subnet/*"], "Action": ["ec2:RunInstances", "ec2:CreateFleet"]}`,
	`{"Sid": "AllowScopedEC2LaunchTemplateAccessActions", "Effect": "Allow", "Resource": "arn:aws:ec2:${region}:*:launch-template/*", "Action": ["ec2:RunInstances", "ec2:CreateFleet"], "Condition": {"StringEquals": {"aws:ResourceTag/kubernetes.io/cluster/${clusterName}": "owned"}, "StringLike": {"aws:ResourceTag/karpenter.sh/nodepool": "*"}}}`,
	`{"Sid": "AllowScopedEC2InstanceActionsWithTags", "Effect": "Allow", "Resource": ["arn:aws:ec2:${region}:*:fleet/*", "arn:aws:ec2:${region}:*:instance/*", "arn:aws:ec2:${region}:*:volume/*", "arn:aws:ec2:${region}:*:network-interface/*", "arn:aws:ec2:${region}:*:launch-template/*", "arn:aws:ec2:${region}:*:spot-instances-request/*"], "Action": ["ec2:RunInstances", "ec2:CreateFleet", "ec2:CreateLaunchTemplate"], "Condition": {"StringEquals": {"aws:RequestTag/kubernetes.io/cluster/${clusterName}": "owned", "aws:RequestTag/eks:eks-cluster-name": "${clusterName}"}, "StringLike": {"aws:RequestTag/karpenter.sh/nodepool": "*"}}}`,
	`{"Sid": "AllowScopedResourceCreationTagging", "Effect": "Allow", "Resource": ["arn:aws:ec2:${region}:*:fleet/*", "arn:aws:ec2:${region}:*:instance/*", "arn:aws:ec2:${region}:*:volume/*", "arn:aws:ec2:${region}:*:network-interface/*", "arn:aws:ec2:${region}:*:launch-template/*", "arn:aws:ec2:${region}:*:spot-instances-request/*"], "Action": "ec2:CreateTags", "Condition": {"StringEquals": {"aws:RequestTag/kubernetes.io/cluster/${clusterName}": "owned", "aws:RequestTag/eks:eks-cluster-name": "${clusterName}", "ec2:CreateAction": ["RunInstances", "CreateFleet", "CreateLaunchTemplate"]}, "StringLike": {"aws:RequestTag/karpenter.sh/nodepool": "*"}}}`,
	`{"Sid": "AllowScopedResourceTagging", "Effect": "Allow", "Resource": "arn:aws:ec2:${region}:*:instance/*", "Action": "ec2:CreateTags", "Condition": {"StringEquals": {"aws:ResourceTag/kubernetes.io/cluster/${clusterName}": "owned"}, "StringLike": {"aws:ResourceTag/karpenter.sh/nodepool": "*"}, "StringEqualsIfExists": {"aws:RequestTag/eks:eks-cluster-name": "${clusterName}"}, "ForAllValues:StringEquals": {"aws:TagKeys": ["eks:eks-cluster-name", "karpenter.sh/nodeclaim", "Name"]}}}`,
	`{"Sid": "AllowScopedDeletion", "Effect": "Allow", "Resource": ["arn:aws:ec2:${region}:*:instance/*", "arn:aws:ec2:${region}:*:launch-template/*"], "Action": ["ec2:TerminateInstances", "ec2:DeleteLaunchTemplate"], "Condition": {"StringEquals": {"aws:ResourceTag/kubernetes.io/cluster/${clusterName}": "owned"}, "StringLike": {"aws:ResourceTag/karpenter.sh/nodepool": "*"}}}`,
	`{"Sid": "AllowRegionalReadActions", "Effect": "Allow", "Resource": "*", "Action": ["ec2:DescribeAvailabilityZones", "ec2:DescribeImages", "ec2:DescribeInstances", "ec2:DescribeInstanceTypeOfferings", "ec2:DescribeInstanceTypes", "ec2:DescribeLaunchTemplates", "ec2:DescribeSecurityGroups", "ec2:DescribeSpotPriceHistory", "ec2:DescribeSubnets"], "Condition": {"StringEquals": {"aws:RequestedRegion": "${region}"}}}`,
	`{"Sid": "AllowSSMReadActions", "Effect": "Allow", "Resource": "arn:aws:ssm:${region}::parameter/aws/service/*", "Action": "ssm:GetParameter"}`,
	`{"Sid": "AllowPricingReadActions", "Effect": "Allow", "Resource": "*", "Action": "pricing:GetProducts"}`,
	`{"Sid": "AllowInterruptionQueueActions", "Effect": "Allow", "Resource": "${queueARN}", "Action": ["sqs:DeleteMessage", "sqs:GetQueueUrl", "sqs:ReceiveMessage"]}`,
	`{"Sid": "AllowPassingInstanceRole", "Effect": "Allow", "Resource": "${nodeRoleARN}", "Action": "iam:PassRole", "Condition": {"StringEquals": {"iam:PassedToService": "ec2.amazonaws.com"}}}`,
	`{"Sid": "AllowAPIServerEndpointDiscovery", "Effect": "Allow", "Resource": "arn:aws:eks:${region}:${accountID}:cluster/${clusterName}", "Action": "eks:DescribeCluster"}`,
}

// controllerPolicy is the IAM policy of Karpenter's controller.
func controllerPolicy(in *input) string {
	statements := strings.NewReplacer(
		"${region}", jsonEscape(in.region),
		"${clusterName}", jsonEscape(in.clusterName),
		"${queueARN}", jsonEscape(in.queueARN),
		"${nodeRoleARN}", jsonEscape(in.nodeRoleARN),
		"${accountID}", jsonEscape(in.accountID),
	).Replace(strings.Join(controllerStatements, ", "))
	return `{"Version": "2012-10-17", "Statement": [` + statements + `]}`
}

// queuePolicyDocument is the policy of the queue. It lets EventBridge send the
// events of the rules, and of no other rule: Karpenter drains nodes on what it
// reads from the queue.
func queuePolicyDocument(in *input) string {
	// arn:aws:sqs:<region>:<account>:<name>. The rules are in the same region and
	// account.
	rules := strings.Replace(in.queueARN[:strings.LastIndex(in.queueARN, ":")+1], ":sqs:", ":events:", 1) + "rule/"
	sources := make([]string, len(interruptionEvents))
	for i, e := range interruptionEvents {
		sources[i] = `"` + jsonEscape(rules+e.ruleName(in.parameters)) + `"`
	}
	return `{"Version": "2012-10-17", "Statement": [{"Sid": "AllowInterruptionEvents", "Effect": "Allow", ` +
		`"Principal": {"Service": "events.amazonaws.com"}, "Action": "sqs:SendMessage", ` +
		`"Resource": "` + jsonEscape(in.queueARN) + `", ` +
		`"Condition": {"ArnEquals": {"aws:SourceArn": [` + strings.Join(sources, ", ") + `]}}}]}`
}

// jsonEscape is s as it stands between the quotes of a JSON string.
func jsonEscape(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s) // a string always encodes
	return strings.TrimSuffix(strings.TrimPrefix(b.String(), `"`), "\"\n")
}
