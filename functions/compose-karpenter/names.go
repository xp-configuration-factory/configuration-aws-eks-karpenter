package main

import "github.com/crossplane/function-sdk-go/resource"

// The composition resource names. Renaming one replaces the live resource: a
// replaced node role or access entry cuts running nodes off from the cluster.
const (
	keyNodeRole          resource.Name = "instanceNodeRole"
	keyNodeRoleEKSPolicy resource.Name = "instanceNodeRoleEKSPolicy"
	keyNodeRoleCNIPolicy resource.Name = "InstanceNodeRoleCNIPolicy" // with a capital I
	keyNodeRoleECRPolicy resource.Name = "instanceNodeRoleECRPolicy"
	keyNodeRoleSSMPolicy resource.Name = "instanceNodeRoleSSMPolicy"
	keyInstanceProfile   resource.Name = "instanceProfile"
	keyAccessEntry       resource.Name = "accessEntry"

	keyQueue                   resource.Name = "sqsQueue"
	keyRuleHealthEvent         resource.Name = "ruleHealthEvent"
	keyRuleInstanceRebalance   resource.Name = "ruleInstanceRebalance"
	keyRuleInstanceStateChange resource.Name = "ruleInstanceStateChange"
	keyRuleSpotInterrupt       resource.Name = "ruleSpotInterrupt"

	keyQueuePolicy               resource.Name = "sqsQueuePolicy"
	keyTargetHealthEvent         resource.Name = "targetHealthEvent"
	keyTargetInstanceRebalance   resource.Name = "targetInstanceRebalance"
	keyTargetInstanceStateChange resource.Name = "targetInstanceStateChange"
	keyTargetSpotInterrupt       resource.Name = "targetSpotInterrupt"

	keyPodIdentity resource.Name = "podIdentity"
	keyChart       resource.Name = "karpenterChart"
	keyNodeClass   resource.Name = "karpenterNodeClass"
	keyNodePool    resource.Name = "karpenterNodePool"
)
