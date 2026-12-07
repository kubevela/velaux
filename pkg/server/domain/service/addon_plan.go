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
	reasons := planReasons{c: pkg.Conditions}
	res := &apis.AddonPlanResponse{Ready: true}
	planRequirements(res, pkg, reasons, met)
	planAddons(res, pkg, reasons, installed)
	lineRows := planCrates(res, pkg, reasons)
	planDefinitions(res, pkg, reasons, lineRows)
	return res
}

// planReasons words why a row of a plan applies, naming each scenario by its
// title in metadata.cue.
type planReasons struct {
	c *pkgaddon.Conditions
}

// labels is scenarios as a person reads them.
func (p planReasons) labels(names []string) string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if p.c != nil && p.c.Scenarios[n].Title() != "" {
			out = append(out, p.c.Scenarios[n].Title())
		} else {
			out = append(out, n)
		}
	}
	return strings.Join(out, " or ")
}

// why is the reason a row applies. A hidden scenario's qualifier is a
// condition ("if the cluster has no Gateway API"), so it is not prefixed.
func (p planReasons) why(from string, scenarios []string) string {
	switch {
	case len(scenarios) == 0 && from == "":
		return "always"
	case len(scenarios) == 0:
		return "from " + from
	case len(scenarios) == 1 && p.c != nil && p.c.Scenarios[scenarios[0]].Hidden:
		return p.labels(scenarios)
	}
	return "for " + p.labels(scenarios)
}

// only is the reason a skipped row is skipped: the scenarios it is for.
func (p planReasons) only(scenarios []string) string {
	if len(scenarios) == 0 {
		return ""
	}
	return "only for " + p.labels(scenarios)
}

// planRequirements adds a row for each requirement, checked with met.
func planRequirements(res *apis.AddonPlanResponse, pkg *pkgaddon.InstallPackage, reasons planReasons, met func(pkgaddon.PlannedRequirement) error) {
	for _, r := range pkg.Plan.Requirements {
		row := apis.AddonPlanRow{Name: requirementName(r), Status: apis.AddonPlanMet, Reason: reasons.why(r.From, r.Scenarios)}
		if err := met(r); err != nil {
			row.Status, row.Reason, res.Ready = apis.AddonPlanIncompatible, err.Error(), false
		}
		res.Requirements = append(res.Requirements, row)
	}
}

// planAddons adds a row for each addon the plan depends on, and for each one
// metadata.cue names only for other scenarios.
func planAddons(res *apis.AddonPlanResponse, pkg *pkgaddon.InstallPackage, reasons planReasons, installed func(string) (bool, string)) {
	planned := map[string]bool{}
	for _, d := range pkg.Plan.Dependencies {
		planned[d.Name] = true
		row := apis.AddonPlanRow{Name: d.Name, Detail: d.Version, Status: apis.AddonPlanInstall, Reason: reasons.why(d.From, d.Scenarios)}
		if ok, version := installed(d.Name); ok {
			row.Status, row.Detail = apis.AddonPlanInstalled, version
		}
		res.Addons = append(res.Addons, row)
	}
	if pkg.Conditions == nil {
		return
	}
	for _, d := range pkg.Conditions.Dependencies {
		if !planned[d.Name] {
			planned[d.Name] = true
			res.Addons = append(res.Addons, apis.AddonPlanRow{Name: d.Name, Detail: d.Version, Status: apis.AddonPlanSkip, Reason: reasons.only(d.Scenarios)})
		}
	}
}

// inlineCrates is the crates an addon ships, by name.
func inlineCrates(pkg *pkgaddon.InstallPackage) map[string]*crate.Crate {
	inline := map[string]*crate.Crate{}
	for _, ic := range pkg.InlineCrates {
		inline[ic.Name] = ic
	}
	return inline
}

// planCrates adds a row for every crate the addon ships or imports, and is
// each line's row by crate/line. A crate whose plan names no lines installs
// every line it has; an imported one's lines are read when it is fetched.
// Parameters come from the values posted, so they are shown to whoever
// planned with them and never stored.
func planCrates(res *apis.AddonPlanResponse, pkg *pkgaddon.InstallPackage, reasons planReasons) map[string]apis.AddonPlanRow {
	plan := pkg.Plan
	inline := inlineCrates(pkg)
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
			row.Lines = plannedLines(pkg.Conditions, name, lines, reasons)
			for _, l := range row.Lines {
				if lines[l.Name] {
					row.Status = apis.AddonPlanInstall
				}
			}
		case inline[name] != nil:
			row.Status, row.Reason = apis.AddonPlanInstall, reasons.why("", nil)
			for _, line := range sortedNames(inline[name].Lines) {
				row.Lines = append(row.Lines, apis.AddonPlanRow{Name: line, Status: apis.AddonPlanInstall, Reason: reasons.why("", nil)})
			}
		default:
			row.Status, row.Reason, row.Detail = apis.AddonPlanInstall, reasons.why("", nil), imported[name].Version
		}
		for _, l := range row.Lines {
			lineRows[name+"/"+l.Name] = l
		}
		res.Crates = append(res.Crates, row)
	}
	return lineRows
}

// plannedLines is a row for each line of the crate name the plan names,
// installed where lines holds it true.
func plannedLines(c *pkgaddon.Conditions, name string, lines map[string]bool, reasons planReasons) []apis.AddonPlanRow {
	var out []apis.AddonPlanRow
	for _, line := range sortedNames(lines) {
		l := apis.AddonPlanRow{Name: line, Status: apis.AddonPlanSkip}
		if lines[line] {
			l.Status, l.Reason = apis.AddonPlanInstall, reasons.why("", nil)
		}
		if c != nil {
			for _, cl := range c.Crates[name].Lines {
				if cl.APIVersion == line {
					if lines[line] {
						l.Reason = reasons.why("", cl.Scenarios)
					} else {
						l.Reason = reasons.only(cl.Scenarios)
					}
				}
			}
		}
		out = append(out, l)
	}
	return out
}

// planDefinitions adds a row for each definition the plan names, and for
// each definition of an inline crate, which follows its line unless
// metadata.cue names it, when it keeps that row and gains its kind.
func planDefinitions(res *apis.AddonPlanResponse, pkg *pkgaddon.InstallPackage, reasons planReasons, lineRows map[string]apis.AddonPlanRow) {
	plan := pkg.Plan
	scenariosOf := map[string][]string{}
	if pkg.Conditions != nil {
		for _, d := range pkg.Conditions.Definitions {
			scenariosOf[d.Name] = d.Scenarios
		}
	}
	for _, name := range sortedNames(plan.Definitions) {
		row := apis.AddonPlanRow{Name: name, Status: apis.AddonPlanSkip, Reason: reasons.only(scenariosOf[name])}
		if plan.Definitions[name] {
			row.Status, row.Reason = apis.AddonPlanInstall, reasons.why("", scenariosOf[name])
		}
		res.Definitions = append(res.Definitions, row)
	}

	named := map[string]int{}
	for i, row := range res.Definitions {
		named[row.Name] = i
	}
	inline := inlineCrates(pkg)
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
