package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	iamv1beta1 "dev.upbound.io/models/io/upbound/m/aws/iam/v1beta1"
)

// nodeTrustPolicy lets EC2 instances use the role. Reformatting it changes the
// spec of every existing role.
const nodeTrustPolicy = `{"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Principal": {"Service": ["ec2.amazonaws.com"]}, "Action": ["sts:AssumeRole"]}]}`

// nodeRoleLabels is the label that other resources select the node role by.
func nodeRoleLabels() *map[string]string { return &map[string]string{"role": "karpenter"} }

// nodeRole is the IAM role of the nodes that Karpenter launches, with its
// policies and its instance profile.
type nodeRole struct{ noValidate }

func (nodeRole) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyNodeRole:          iamRole(in),
		keyNodeRoleEKSPolicy: nodePolicy(in, "arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy"),
		keyNodeRoleCNIPolicy: nodePolicy(in, "arn:aws:iam::aws:policy/AmazonEKS_CNI_Policy"),
		keyNodeRoleECRPolicy: nodePolicy(in, "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly"),
		keyNodeRoleSSMPolicy: nodePolicy(in, "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"),
		keyInstanceProfile:   instanceProfile(in),
	})
	return built{resources: resources}, err
}

func iamRole(in *input) *iamv1beta1.Role {
	return &iamv1beta1.Role{
		APIVersion: ptr.To(iamv1beta1.RoleAPIVersioniamAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(iamv1beta1.RoleKindRole),
		Metadata:   &metav1.ObjectMeta{GenerateName: in.namePrefix(), Labels: nodeRoleLabels()},
		Spec: &iamv1beta1.RoleSpec{
			ManagementPolicies: policies[iamv1beta1.RoleSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[iamv1beta1.RoleSpecProviderConfigRef](in.parameters),
			ForProvider:        &iamv1beta1.RoleSpecForProvider{AssumeRolePolicy: ptr.To(nodeTrustPolicy)},
		},
	}
}

func nodePolicy(in *input, policyARN string) *iamv1beta1.RolePolicyAttachment {
	return &iamv1beta1.RolePolicyAttachment{
		APIVersion: ptr.To(iamv1beta1.RolePolicyAttachmentAPIVersioniamAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(iamv1beta1.RolePolicyAttachmentKindRolePolicyAttachment),
		Spec: &iamv1beta1.RolePolicyAttachmentSpec{
			ManagementPolicies: policies[iamv1beta1.RolePolicyAttachmentSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[iamv1beta1.RolePolicyAttachmentSpecProviderConfigRef](in.parameters),
			ForProvider: &iamv1beta1.RolePolicyAttachmentSpecForProvider{
				PolicyArn: ptr.To(policyARN),
				RoleSelector: &iamv1beta1.RolePolicyAttachmentSpecForProviderRoleSelector{
					MatchControllerRef: ptr.To(true),
					MatchLabels:        nodeRoleLabels(),
				},
			},
		},
	}
}

func instanceProfile(in *input) *iamv1beta1.InstanceProfile {
	return &iamv1beta1.InstanceProfile{
		APIVersion: ptr.To(iamv1beta1.InstanceProfileAPIVersioniamAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(iamv1beta1.InstanceProfileKindInstanceProfile),
		Spec: &iamv1beta1.InstanceProfileSpec{
			ManagementPolicies: policies[iamv1beta1.InstanceProfileSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  awsProviderConfigRef[iamv1beta1.InstanceProfileSpecProviderConfigRef](in.parameters),
			ForProvider: &iamv1beta1.InstanceProfileSpecForProvider{
				RoleSelector: &iamv1beta1.InstanceProfileSpecForProviderRoleSelector{
					MatchControllerRef: ptr.To(true),
					MatchLabels:        nodeRoleLabels(),
				},
			},
		},
	}
}
