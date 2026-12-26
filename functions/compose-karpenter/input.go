package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	*parameters

	// What the composed resources report. A value is empty until it is
	// reported: only a resource behind an open gate may use it.
	clusterName         string
	queueARN            string
	queueName           string
	nodeRoleARN         string
	accountID           string // of the node role
	instanceProfileName string

	// What the targets and the queue policy were composed with, empty for one
	// that isn't observed. They keep it while the queue doesn't report its ARN.
	observedTargetARNs  map[resource.Name]string
	observedQueuePolicy string

	eventDeliveryGate gate
	podIdentityGate   gate
	chartGate         gate
	nodeClassGate     gate
}

func newInput(req *fnv1.RunFunctionRequest) (*input, error) {
	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composite resource")
	}
	var xr platformawsv1alpha1.Karpenter
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		return nil, errors.Wrap(err, "cannot convert composite resource")
	}
	p, err := parseParameters(&xr)
	if err != nil {
		return nil, err
	}
	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composed resources")
	}

	clusterName := reportedBy(observed, keyAccessEntry, "status.atProvider.clusterName")
	queueARN := reportedBy(observed, keyQueue, "status.atProvider.arn")
	queueName := reportedBy(observed, keyQueue, "status.atProvider.name")
	nodeRoleARN := reportedBy(observed, keyNodeRole, "status.atProvider.arn")
	instanceProfileARN := reportedBy(observed, keyInstanceProfile, "status.atProvider.arn")
	controllerRoleARN := reportedBy(observed, keyPodIdentity, "status.podIdentity.roleArn")
	observedTargetARNs := make(map[resource.Name]string, len(interruptionEvents))
	for _, e := range interruptionEvents {
		observedTargetARNs[e.target] = reportedBy(observed, e.target, "spec.forProvider.arn").value
	}
	return &input{
		parameters:          p,
		clusterName:         clusterName.value,
		queueARN:            queueARN.value,
		queueName:           queueName.value,
		nodeRoleARN:         nodeRoleARN.value,
		accountID:           accountID(nodeRoleARN.value),
		instanceProfileName: instanceProfileName(instanceProfileARN.value),
		observedTargetARNs:  observedTargetARNs,
		observedQueuePolicy: reportedBy(observed, keyQueuePolicy, "spec.forProvider.policy").value,
		eventDeliveryGate:   newGate(queueARN),
		podIdentityGate:     newGate(clusterName, queueARN, nodeRoleARN),
		chartGate:           newGate(clusterName, queueName, controllerRoleARN),
		nodeClassGate:       newGate(clusterName, instanceProfileARN),
	}, nil
}

// reported is a value that a composed resource has, mostly in its status.
type reported struct {
	resource resource.Name
	path     string
	value    string // empty until it is reported
}

func reportedBy(observed map[resource.Name]resource.ObservedComposed, name resource.Name, path string) reported {
	r := reported{resource: name, path: path}
	if o, ok := observed[name]; ok {
		// A field that isn't there leaves the value empty.
		r.value, _ = o.Resource.GetString(path)
	}
	return r
}

// A gate is open once every value that a resource is built from is reported. It
// doesn't look at whether the resource exists: without the values it can't be
// built, so a gate that closes again drops it, unless its component keeps the
// values it was built with.
type gate struct {
	open     bool
	waitsFor []reported
}

func newGate(values ...reported) gate {
	var g gate
	for _, v := range values {
		if v.value == "" {
			g.waitsFor = append(g.waitsFor, v)
		}
	}
	g.open = len(g.waitsFor) == 0
	return g
}

// closed is what a component contributes while the gate of its resource is
// closed: only the message that says what the resource waits for.
func (g gate) closed(name resource.Name) built {
	waitsFor := make([]string, len(g.waitsFor))
	for i, v := range g.waitsFor {
		waitsFor[i] = fmt.Sprintf("%s reports %s", v.resource, v.path)
	}
	return built{messages: []string{fmt.Sprintf("%s is composed once %s", name, strings.Join(waitsFor, " and "))}}
}

var (
	iamARNPattern             = regexp.MustCompile(`arn:aws:iam::(\d+):.*`)
	instanceProfileARNPattern = regexp.MustCompile(`arn:aws:iam::\d+:instance-profile/(.+)`)
)

// accountID is the account in the ARN of an IAM resource. An ARN of another form
// is returned whole.
func accountID(arn string) string { return iamARNPattern.ReplaceAllString(arn, "$1") }

// instanceProfileName is the name in the ARN of an instance profile, with its
// path. An ARN of another form is returned whole.
func instanceProfileName(arn string) string {
	return instanceProfileARNPattern.ReplaceAllString(arn, "$1")
}
