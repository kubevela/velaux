/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package service

import (
	"context"
	"fmt"

	"github.com/Masterminds/semver/v3"
	"github.com/oam-dev/kubevela/apis/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// reconciliationSince is the first KubeVela whose controller honours the
// resync interval and workflow restart annotations.
var reconciliationSince = semver.MustParse("v1.11.0")

// workflowsSince is the first KubeVela whose controller runs a step's forEach
// and finds a workflowRef in the system namespace.
var workflowsSince = semver.MustParse("v1.12.0-alpha.1")

// controllerCapabilities is what the cluster's vela-core can do, read from its
// version the way an addon's system requirements are. A version that cannot
// be read, such as a branch build, an image by digest or a development chart's
// 0.1.0, is assumed to have every capability.
func controllerCapabilities(ctx context.Context, cli client.Client) apisv1.ControllerCapabilities {
	caps := apisv1.ControllerCapabilities{ReconcileInterval: true, WorkflowRestart: true, WorkflowLoops: true, GlobalSharedWorkflows: true}
	if cli == nil {
		return caps
	}
	caps.VelaCoreVersion = cachedKubeVelaVersion(ctx, cli, types.DefaultKubeVelaNS)
	v := readableVersion(caps.VelaCoreVersion)
	if v == nil {
		return caps
	}
	caps.ReconcileInterval = !v.LessThan(reconciliationSince)
	caps.WorkflowRestart = caps.ReconcileInterval
	caps.WorkflowLoops = !v.LessThan(workflowsSince)
	caps.GlobalSharedWorkflows = caps.WorkflowLoops
	return caps
}

// needsReconciliation refuses a reconciliation setting the controller would
// not honour.
func needsReconciliation(ctx context.Context, cli client.Client, has func(apisv1.ControllerCapabilities) bool) error {
	return needsController(ctx, cli, reconciliationSince, has)
}

// needsWorkflows refuses a workflow feature the controller would not run.
func needsWorkflows(ctx context.Context, cli client.Client, has func(apisv1.ControllerCapabilities) bool) error {
	return needsController(ctx, cli, workflowsSince, has)
}

// needsController refuses what the controller lacks, naming the KubeVela that
// has it.
func needsController(ctx context.Context, cli client.Client, since *semver.Version, has func(apisv1.ControllerCapabilities) bool) error {
	caps := controllerCapabilities(ctx, cli)
	if has(caps) {
		return nil
	}
	return bcode.ErrNeedsNewerKubeVela.SetMessage(fmt.Sprintf(
		"this needs KubeVela %s or later; the cluster runs %s", since.Original(), caps.VelaCoreVersion))
}

// needsLoops refuses steps that loop where the controller cannot run them.
func needsLoops(ctx context.Context, cli client.Client, steps []apisv1.WorkflowStep) error {
	for _, step := range steps {
		if step.ForEach != nil {
			return needsWorkflows(ctx, cli, func(c apisv1.ControllerCapabilities) bool { return c.WorkflowLoops })
		}
	}
	return nil
}
