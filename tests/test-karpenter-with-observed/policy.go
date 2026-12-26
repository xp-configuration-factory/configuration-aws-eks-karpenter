package main

import "strings"

// queuePolicy is the policy of the queue of allReported: it lets EventBridge send the events of the four rules of the XR with
// this id. The rules are in the account and the region of the queue.
func queuePolicy(id string) string {
	return strings.ReplaceAll(`{"Version": "2012-10-17", "Statement": [`+
		`{"Sid": "AllowInterruptionEvents", "Effect": "Allow", "Principal": {"Service": "events.amazonaws.com"}, "Action": "sqs:SendMessage", "Resource": "arn:aws:sqs:us-west-2:210987654321:my-queue", "Condition": {"ArnEquals": {"aws:SourceArn": ["arn:aws:events:us-west-2:210987654321:rule/${id}-healthevent", "arn:aws:events:us-west-2:210987654321:rule/${id}-instancerebalance", "arn:aws:events:us-west-2:210987654321:rule/${id}-instancestatechange", "arn:aws:events:us-west-2:210987654321:rule/${id}-spotinterrupt"]}}}`+
		`]}`, "${id}", id)
}

// controllerPolicy is the policy of the controller's role for the region eu-central-1, the cluster my-cluster and the queue
// and the node role of allReported. It is one string, compared byte for byte: another string, even with the same meaning,
// updates the role of every cluster. The lines are joined as they are.
const controllerPolicy = `{"Version": "2012-10-17", "Statement": [` +
	`{"Sid": "AllowScopedEC2InstanceActions", "Effect": "Allow", "Resource": ["arn:aws:ec2:eu-central-1::image/*", "arn:aws:ec2:eu-central-1::snapshot/*", "arn:aws:ec2:eu-central-1:*:spot-instances-request/*", "arn:aws:ec2:eu-central-1:*:security-group/*", "arn:aws:ec2:eu-central-1:*:subnet/*"], "Action": ["ec2:RunInstances", "ec2:CreateFleet"]}, ` +
	`{"Sid": "AllowScopedEC2LaunchTemplateAccessActions", "Effect": "Allow", "Resource": "arn:aws:ec2:eu-central-1:*:launch-template/*", "Action": ["ec2:RunInstances", "ec2:CreateFleet"], "Condition": {"StringEquals": {"aws:ResourceTag/kubernetes.io/cluster/my-cluster": "owned"}, "StringLike": {"aws:ResourceTag/karpenter.sh/nodepool": "*"}}}, ` +
	`{"Sid": "AllowScopedEC2InstanceActionsWithTags", "Effect": "Allow", "Resource": ["arn:aws:ec2:eu-central-1:*:fleet/*", "arn:aws:ec2:eu-central-1:*:instance/*", "arn:aws:ec2:eu-central-1:*:volume/*", "arn:aws:ec2:eu-central-1:*:network-interface/*", "arn:aws:ec2:eu-central-1:*:launch-template/*", "arn:aws:ec2:eu-central-1:*:spot-instances-request/*"], "Action": ["ec2:RunInstances", "ec2:CreateFleet", "ec2:CreateLaunchTemplate"], "Condition": {"StringEquals": {"aws:RequestTag/kubernetes.io/cluster/my-cluster": "owned", "aws:RequestTag/eks:eks-cluster-name": "my-cluster"}, "StringLike": {"aws:RequestTag/karpenter.sh/nodepool": "*"}}}, ` +
	`{"Sid": "AllowScopedResourceCreationTagging", "Effect": "Allow", "Resource": ["arn:aws:ec2:eu-central-1:*:fleet/*", "arn:aws:ec2:eu-central-1:*:instance/*", "arn:aws:ec2:eu-central-1:*:volume/*", "arn:aws:ec2:eu-central-1:*:network-interface/*", "arn:aws:ec2:eu-central-1:*:launch-template/*", "arn:aws:ec2:eu-central-1:*:spot-instances-request/*"], "Action": "ec2:CreateTags", "Condition": {"StringEquals": {"aws:RequestTag/kubernetes.io/cluster/my-cluster": "owned", "aws:RequestTag/eks:eks-cluster-name": "my-cluster", "ec2:CreateAction": ["RunInstances", "CreateFleet", "CreateLaunchTemplate"]}, "StringLike": {"aws:RequestTag/karpenter.sh/nodepool": "*"}}}, ` +
	`{"Sid": "AllowScopedResourceTagging", "Effect": "Allow", "Resource": "arn:aws:ec2:eu-central-1:*:instance/*", "Action": "ec2:CreateTags", "Condition": {"StringEquals": {"aws:ResourceTag/kubernetes.io/cluster/my-cluster": "owned"}, "StringLike": {"aws:ResourceTag/karpenter.sh/nodepool": "*"}, "StringEqualsIfExists": {"aws:RequestTag/eks:eks-cluster-name": "my-cluster"}, "ForAllValues:StringEquals": {"aws:TagKeys": ["eks:eks-cluster-name", "karpenter.sh/nodeclaim", "Name"]}}}, ` +
	`{"Sid": "AllowScopedDeletion", "Effect": "Allow", "Resource": ["arn:aws:ec2:eu-central-1:*:instance/*", "arn:aws:ec2:eu-central-1:*:launch-template/*"], "Action": ["ec2:TerminateInstances", "ec2:DeleteLaunchTemplate"], "Condition": {"StringEquals": {"aws:ResourceTag/kubernetes.io/cluster/my-cluster": "owned"}, "StringLike": {"aws:ResourceTag/karpenter.sh/nodepool": "*"}}}, ` +
	`{"Sid": "AllowRegionalReadActions", "Effect": "Allow", "Resource": "*", "Action": ["ec2:DescribeAvailabilityZones", "ec2:DescribeImages", "ec2:DescribeInstances", "ec2:DescribeInstanceTypeOfferings", "ec2:DescribeInstanceTypes", "ec2:DescribeLaunchTemplates", "ec2:DescribeSecurityGroups", "ec2:DescribeSpotPriceHistory", "ec2:DescribeSubnets"], "Condition": {"StringEquals": {"aws:RequestedRegion": "eu-central-1"}}}, ` +
	`{"Sid": "AllowSSMReadActions", "Effect": "Allow", "Resource": "arn:aws:ssm:eu-central-1::parameter/aws/service/*", "Action": "ssm:GetParameter"}, ` +
	`{"Sid": "AllowPricingReadActions", "Effect": "Allow", "Resource": "*", "Action": "pricing:GetProducts"}, ` +
	`{"Sid": "AllowInterruptionQueueActions", "Effect": "Allow", "Resource": "arn:aws:sqs:us-west-2:210987654321:my-queue", "Action": ["sqs:DeleteMessage", "sqs:GetQueueUrl", "sqs:ReceiveMessage"]}, ` +
	`{"Sid": "AllowPassingInstanceRole", "Effect": "Allow", "Resource": "arn:aws:iam::123456789012:role/ka-role", "Action": "iam:PassRole", "Condition": {"StringEquals": {"iam:PassedToService": "ec2.amazonaws.com"}}}, ` +
	`{"Sid": "AllowAPIServerEndpointDiscovery", "Effect": "Allow", "Resource": "arn:aws:eks:eu-central-1:123456789012:cluster/my-cluster", "Action": "eks:DescribeCluster"}` +
	`]}`
