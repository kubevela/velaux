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
	"sort"
	"strings"

	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/appfile"

	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// capTypeOfKind is the KubeVela capability type of a definition kind.
var capTypeOfKind = map[string]types.CapType{
	kindComponentDefinition:    types.TypeComponentDefinition,
	kindTraitDefinition:        types.TypeTrait,
	kindPolicyDefinition:       types.TypePolicy,
	kindWorkflowStepDefinition: types.TypeWorkflowStep,
	kindSourceDefinition:       types.TypeSource,
}

// definitionReplacing is the one definition of kind, in the request's scope,
// that declares it replaces old: the project's namespace first, then the
// system namespace, the first holding one deciding, as KubeVela searches. It
// returns the definition's object name and the scope that reads it. Definitions
// are read as VelaUX, as the exact lookup reads them. Two in one namespace, or
// one whose replaces labels and annotation disagree, are refused as KubeVela
// refuses them; a search that fails finds nothing, as it does in KubeVela.
func (d *definitionServiceImpl) definitionReplacing(ctx context.Context, kind, old string) (string, DefinitionScope, bool, error) {
	capType, ok := capTypeOfKind[kind]
	if !ok || strings.Contains(old, "@") {
		return "", DefinitionScope{}, false, nil
	}
	places, err := d.searchPlaces(ctx)
	if err != nil {
		return "", DefinitionScope{}, false, err
	}
	for _, p := range places {
		claimers, err := appfile.DefinitionsReplacing(ctx, p.read, capType, old, client.InNamespace(p.namespace))
		if err != nil {
			if appfile.IsTypeReferenceError(err) {
				return "", DefinitionScope{}, false, bcode.ErrDefinitionRedirectRefused.SetMessage(err.Error())
			}
			klog.InfoS("search for a definition replacing a type failed", "type", old, "err", err)
			return "", DefinitionScope{}, false, nil
		}
		switch len(claimers) {
		case 0:
			continue
		case 1:
			return claimers[0].GetName(), p.scope, true, nil
		default:
			names := make([]string, 0, len(claimers))
			for _, c := range claimers {
				names = append(names, appfile.DefinitionReference(c))
			}
			sort.Strings(names)
			return "", DefinitionScope{}, false, bcode.ErrDefinitionRedirectRefused.SetMessage(fmt.Sprintf(
				"no definition named %q; more than one definition replaces it: %s; name the one to use", old, strings.Join(names, ", ")))
		}
	}
	return "", DefinitionScope{}, false, nil
}

// searchPlace is a namespace a redirect is searched in and the scope that
// reads a definition found there.
type searchPlace struct {
	definitionPlace
	scope DefinitionScope
}

// searchPlaces are the namespaces the request's scope reads, in the order
// placeOf tries them.
func (d *definitionServiceImpl) searchPlaces(ctx context.Context) ([]searchPlace, error) {
	scope := definitionScopeFrom(ctx)
	global := searchPlace{definitionPlace: d.systemPlace(), scope: DefinitionScope{Project: scope.Project, Scope: definitionScopeGlobal}}
	switch scope.Scope {
	case definitionScopeGlobal:
		return []searchPlace{global}, nil
	case definitionScopeProject, "":
	default:
		return nil, bcode.ErrDefinitionScope
	}
	if scope.Project == "" {
		if scope.Scope == definitionScopeProject {
			return nil, bcode.ErrProjectIsNotExist
		}
		return []searchPlace{global}, nil
	}
	namespace, err := projectNamespace(ctx, d.Store, scope.Project)
	if err != nil {
		return nil, err
	}
	project := searchPlace{
		definitionPlace: definitionPlace{namespace: namespace, read: d.ServerKubeClient, write: d.ServerKubeClient},
		scope:           DefinitionScope{Project: scope.Project, Scope: definitionScopeProject},
	}
	if scope.Scope == definitionScopeProject {
		return []searchPlace{project}, nil
	}
	return []searchPlace{project, global}, nil
}
