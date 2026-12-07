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
	"errors"
	"sort"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/oam-dev/kubevela/pkg/crate"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	apiutils "github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// PlanAddon plans enabling addon name with req's values against this cluster,
// installing nothing. The package is read as enabling reads it, and the plan
// depends on the values alone.
func (u *addonServiceImpl) PlanAddon(ctx context.Context, name string, req apis.EnableAddonRequest) (*apis.AddonPlanResponse, error) {
	registries, err := u.RegistryDS.ListRegistries(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range registries {
		if req.RegistryName != "" && r.Name != req.RegistryName {
			continue
		}
		pkg, err := pkgaddon.LoadInstallPackage(apiutils.AsVelaUXAdmin(ctx), u.KubeClient, r, u.addonRegistryCache, name, req.Version)
		if errors.Is(err, pkgaddon.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		planned, err := pkgaddon.PlanFor(ctx, pkg, req.Args)
		if err != nil {
			return &apis.AddonPlanResponse{Error: err.Error()}, nil
		}
		res := planRows(planned, u.dependencyInstalled(ctx), u.requirementMet(ctx, planned))
		// Upgrading an enabled addon is checked against its upgrade rules, as
		// the enable checks it; a fresh enable is not.
		if _, _, err := pkgaddon.CheckUpgrade(ctx, u.KubeClient, planned, req.Args, pkgaddon.UpgradeInputs{Acknowledged: req.Acknowledge}); err != nil {
			if check, ok := upgradeCheckOf(err); ok {
				res.Upgrade, res.Ready = check, false
			} else {
				res.Error, res.Ready = err.Error(), false
			}
		}
		return res, nil
	}
	return nil, bcode.ErrAddonNotExist
}

// dependencyInstalled reports whether an addon is enabled, and at which version.
func (u *addonServiceImpl) dependencyInstalled(ctx context.Context) func(string) (bool, string) {
	return func(name string) (bool, string) {
		status, err := pkgaddon.GetAddonStatus(ctx, u.KubeClient, name)
		if err != nil || status.AddonPhase == string(apis.AddonPhaseDisabled) {
			return false, ""
		}
		return true, status.InstalledVersion
	}
}

// requirementMet checks one planned requirement against this cluster, as the
// enable would check it.
func (u *addonServiceImpl) requirementMet(ctx context.Context, pkg *pkgaddon.InstallPackage) func(pkgaddon.PlannedRequirement) error {
	return func(r pkgaddon.PlannedRequirement) error {
		if r.From == pkgaddon.MetadataFileName {
			return pkgaddon.ValidateSystemRequirements(ctx, &pkgaddon.SystemRequirements{VelaVersion: r.Vela, KubernetesVersion: r.Kubernetes}, u.KubeClient, u.discoveryClient)
		}
		one := &pkgaddon.Plan{Requirements: []pkgaddon.PlannedRequirement{r}}
		return pkgaddon.CheckConditionalRequirements(ctx, u.KubeClient, u.discoveryClient, pkg, one)
	}
}

// planRows lays a planned package out as rows: what applies, each with what
// the enable does with it, and what metadata.cue names for other scenarios as
// skipped.
func planRows(pkg *pkgaddon.InstallPackage, installed func(string) (bool, string), met func(pkgaddon.PlannedRequirement) error) *apis.AddonPlanResponse {
	plan := pkg.Plan
	c := pkg.Conditions
	labels := func(names []string) string {
		out := make([]string, 0, len(names))
		for _, n := range names {
			if c != nil && c.Scenarios[n].Title() != "" {
				out = append(out, c.Scenarios[n].Title())
			} else {
				out = append(out, n)
			}
		}
		return strings.Join(out, " or ")
	}
	// A hidden scenario's qualifier is a condition ("if the cluster has no
	// Gateway API"), so it is not prefixed.
	why := func(from string, scenarios []string) string {
		switch {
		case len(scenarios) == 0 && from == "":
			return "always"
		case len(scenarios) == 0:
			return "from " + from
		case len(scenarios) == 1 && c != nil && c.Scenarios[scenarios[0]].Hidden:
			return labels(scenarios)
		}
		return "for " + labels(scenarios)
	}
	only := func(scenarios []string) string {
		if len(scenarios) == 0 {
			return ""
		}
		return "only for " + labels(scenarios)
	}

	res := &apis.AddonPlanResponse{Ready: true}
	for _, r := range plan.Requirements {
		row := apis.AddonPlanRow{Name: requirementName(r), Status: apis.AddonPlanMet, Reason: why(r.From, r.Scenarios)}
		if err := met(r); err != nil {
			row.Status, row.Reason, res.Ready = apis.AddonPlanIncompatible, err.Error(), false
		}
		res.Requirements = append(res.Requirements, row)
	}

	planned := map[string]bool{}
	for _, d := range plan.Dependencies {
		planned[d.Name] = true
		row := apis.AddonPlanRow{Name: d.Name, Detail: d.Version, Status: apis.AddonPlanInstall, Reason: why(d.From, d.Scenarios)}
		if ok, version := installed(d.Name); ok {
			row.Status, row.Detail = apis.AddonPlanInstalled, version
		}
		res.Addons = append(res.Addons, row)
	}
	if c != nil {
		for _, d := range c.Dependencies {
			if !planned[d.Name] {
				planned[d.Name] = true
				res.Addons = append(res.Addons, apis.AddonPlanRow{Name: d.Name, Detail: d.Version, Status: apis.AddonPlanSkip, Reason: only(d.Scenarios)})
			}
		}
	}

	// Every crate the addon ships or imports gets a row. A crate whose plan
	// names no lines installs every line it has; an imported one's lines are
	// read when it is fetched. Parameters come from the values posted, so
	// they are shown to whoever planned with them and never stored.
	inline := map[string]*crate.Crate{}
	for _, ic := range pkg.InlineCrates {
		inline[ic.Name] = ic
	}
	imported := map[string]pkgaddon.CrateImport{}
	for _, imp := range pkg.Imports {
		if imp.Enabled {
			imported[imp.Crate] = imp
		}
	}
	crateNames := map[string]bool{}
	for _, m := range []map[string]bool{keysOf(plan.Crates), keysOf(inline), keysOf(imported)} {
		for name := range m {
			crateNames[name] = true
		}
	}
	lineRows := map[string]apis.AddonPlanRow{}
	for _, name := range sortedNames(crateNames) {
		row := apis.AddonPlanRow{Name: name, Status: apis.AddonPlanSkip, Parameters: plan.CrateParameters(name)}
		lines := plan.Crates[name].Lines
		switch {
		case len(lines) > 0:
			for _, line := range sortedNames(lines) {
				l := apis.AddonPlanRow{Name: line, Status: apis.AddonPlanSkip}
				if lines[line] {
					l.Status, row.Status, l.Reason = apis.AddonPlanInstall, apis.AddonPlanInstall, why("", nil)
				}
				if c != nil {
					for _, cl := range c.Crates[name].Lines {
						if cl.APIVersion == line {
							if lines[line] {
								l.Reason = why("", cl.Scenarios)
							} else {
								l.Reason = only(cl.Scenarios)
							}
						}
					}
				}
				row.Lines = append(row.Lines, l)
			}
		case inline[name] != nil:
			row.Status, row.Reason = apis.AddonPlanInstall, why("", nil)
			for _, line := range sortedNames(inline[name].Lines) {
				row.Lines = append(row.Lines, apis.AddonPlanRow{Name: line, Status: apis.AddonPlanInstall, Reason: why("", nil)})
			}
		default:
			row.Status, row.Reason, row.Detail = apis.AddonPlanInstall, why("", nil), imported[name].Version
		}
		for _, l := range row.Lines {
			lineRows[name+"/"+l.Name] = l
		}
		res.Crates = append(res.Crates, row)
	}

	scenariosOf := map[string][]string{}
	if c != nil {
		for _, d := range c.Definitions {
			scenariosOf[d.Name] = d.Scenarios
		}
	}
	for _, name := range sortedNames(plan.Definitions) {
		row := apis.AddonPlanRow{Name: name, Status: apis.AddonPlanSkip, Reason: only(scenariosOf[name])}
		if plan.Definitions[name] {
			row.Status, row.Reason = apis.AddonPlanInstall, why("", scenariosOf[name])
		}
		res.Definitions = append(res.Definitions, row)
	}

	// A crate's definitions follow their line, unless metadata.cue names one,
	// which keeps the row above and gains its kind.
	named := map[string]int{}
	for i, row := range res.Definitions {
		named[row.Name] = i
	}
	for _, name := range sortedNames(inline) {
		for _, line := range sortedNames(inline[name].Lines) {
			l := lineRows[name+"/"+line]
			for _, d := range inline[name].Lines[line].Definitions {
				obj := unstructured.Unstructured{Object: d}
				full := name + "/" + line + "/" + obj.GetName()
				if i, ok := named[full]; ok {
					res.Definitions[i].Detail = obj.GetKind()
					continue
				}
				res.Definitions = append(res.Definitions, apis.AddonPlanRow{Name: full, Detail: obj.GetKind(), Status: l.Status, Reason: l.Reason})
			}
		}
	}
	sort.SliceStable(res.Definitions, func(i, j int) bool { return res.Definitions[i].Name < res.Definitions[j].Name })
	return res
}

// keysOf is a map's keys as a set.
func keysOf[V any](m map[string]V) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

// requirementName is a requirement as a person reads it.
func requirementName(r pkgaddon.PlannedRequirement) string {
	var parts []string
	if r.Vela != "" {
		parts = append(parts, "KubeVela "+r.Vela)
	}
	if r.Kubernetes != "" {
		parts = append(parts, "Kubernetes "+r.Kubernetes)
	}
	if len(r.FeatureGates) > 0 {
		parts = append(parts, "feature gates "+strings.Join(r.FeatureGates, ", "))
	}
	return strings.Join(parts, ", ")
}

func sortedNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
