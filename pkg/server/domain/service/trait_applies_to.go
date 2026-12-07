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
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/appfile"
	"github.com/oam-dev/kubevela/pkg/oam"
	oamutil "github.com/oam-dev/kubevela/pkg/oam/util"
)

// The rules below follow KubeVela's Application webhook, which refuses a trait
// whose appliesToWorkloads leaves out the component's workload. KubeVela keeps
// them unexported in the webhook package, so they are kept in step here.

// workloadOfComponentType returns the workload a component of compType runs,
// as <plural>.<group>, resolved in namespace as admission resolves it. Empty
// means any trait applies: the type does not resolve, or its workload is not
// known (autodetect, or a kind the cluster does not serve).
func workloadOfComponentType(ctx context.Context, cli client.Client, namespace, compType string) (string, error) {
	ctx = oamutil.SetNamespaceInCtx(ctx, namespace)
	name, err := appfile.ResolveCrateType(ctx, cli, compType, types.TypeComponentDefinition)
	if err != nil {
		klog.V(4).InfoS("Offering every trait for a component type that does not resolve", "type", compType, "err", err)
		return "", nil
	}
	cd := &v1beta1.ComponentDefinition{}
	if err := oamutil.GetCapabilityDefinition(ctx, cli, cd, name, nil); err != nil {
		if apierrors.IsNotFound(err) {
			return "", nil
		}
		return "", err
	}
	if cd.Spec.Extends != "" {
		inherited, err := appfile.InheritedComponentDefinition(ctx, cli, cd, nil)
		if err != nil {
			klog.V(4).InfoS("Offering every trait for a component type whose extends chain does not resolve", "type", compType, "err", err)
			return "", nil
		}
		cd = inherited
	}
	return workloadOf(ctx, cli, cd)
}

// workloadOf returns cd's workload as <plural>.<group>, or "" if it has none.
// With a GVK, spec.workload.type is the mapped name (mapped here if missing).
// Without one, spec.workload.type names a WorkloadDefinition.
func workloadOf(ctx context.Context, cli client.Client, cd *v1beta1.ComponentDefinition) (string, error) {
	w := cd.Spec.Workload
	if w.Type == types.AutoDetectWorkloadDefinition {
		return "", nil
	}
	if w.Definition == (common.WorkloadGVK{}) {
		ns := cd.Namespace
		if ns == "" {
			ns = oam.SystemDefinitionNamespace
		}
		return workloadDefinitionRef(oamutil.SetNamespaceInCtx(ctx, ns), cli, w.Type)
	}
	if w.Type != "" {
		return w.Type, nil
	}
	ref, err := oamutil.ConvertWorkloadGVK2Definition(cli.RESTMapper(), w.Definition)
	if err != nil {
		if meta.IsNoMatchError(err) {
			return "", nil
		}
		return "", err
	}
	return ref.Name, nil
}

// workloadDefinitionRef returns the workload a WorkloadDefinition refers to.
// WorkloadDefinitions are named after their workload, so the name is the fallback.
func workloadDefinitionRef(ctx context.Context, cli client.Client, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	wd := &v1beta1.WorkloadDefinition{}
	if err := oamutil.GetDefinition(ctx, cli, wd, name); err != nil {
		if apierrors.IsNotFound(err) {
			return name, nil
		}
		return "", err
	}
	if wd.Spec.Reference.Name == "" {
		return name, nil
	}
	return wd.Spec.Reference.Name, nil
}

// traitAppliesTo reports whether the trait def may be added to a component
// running workload, reading appliesToWorkloads through its extends chain. A
// chain that does not resolve is not checked, as admission leaves it to render.
func traitAppliesTo(ctx context.Context, cli client.Client, def unstructured.Unstructured, workload string) bool {
	if workload == "" {
		return true
	}
	td := &v1beta1.TraitDefinition{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(def.Object, td); err != nil {
		return false
	}
	if td.Spec.Extends != "" {
		inherited, err := appfile.InheritedTraitDefinition(ctx, cli, td, nil)
		if err != nil {
			klog.V(4).InfoS("Offering a trait whose extends chain does not resolve", "trait", td.Name, "err", err)
			return true
		}
		td = inherited
	}
	rules := td.Spec.AppliesToWorkloads
	return len(rules) == 0 || slices.ContainsFunc(rules, func(rule string) bool {
		return appliesToRuleMatches(rule, workload)
	})
}

// appliesToRuleMatches checks one appliesToWorkloads entry against a workload:
// "*" matches any, "*.apps" any in that group, "deployments.apps" only that
// one, and a "/v1" suffix is ignored.
func appliesToRuleMatches(rule, workload string) bool {
	rule, _, _ = strings.Cut(rule, "/")
	switch {
	case rule == "*":
		return true
	case strings.HasPrefix(rule, "*."):
		return schema.ParseGroupResource(workload).Group == strings.TrimPrefix(rule, "*.")
	default:
		return rule == workload
	}
}
