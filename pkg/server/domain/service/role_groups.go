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
	"sort"
	"strings"

	rbacv1 "k8s.io/api/rbac/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/utils"
)

// clusterResources are the platform resources a non-admin changes on the cluster as themselves,
// in their roles' groups. The rest are VelaUX's own records, or written by VelaUX itself.
var clusterResources = []string{"*", "cluster", resourceAddon, "addonRegistry", resourceConfig, resourceDefinition, "sharedWorkflow", "defkit", "package"}

// writesToCluster tells whether perm lets a role change something on the cluster.
func writesToCluster(perm *model.Permission) bool {
	if perm.Effect == permissionDeny {
		return false
	}
	writes := slices.ContainsFunc(perm.Actions, func(a string) bool {
		return a != actionDetail && a != actionList && a != actionProperties
	})
	return writes && slices.ContainsFunc(perm.Resources, func(r string) bool {
		return slices.Contains(clusterResources, strings.SplitN(r, ":", 2)[0])
	})
}

// writingRoles lists the platform roles, admin aside, that change something on the cluster.
func (p *rbacServiceImpl) writingRoles(ctx context.Context) ([]string, error) {
	entities, err := p.Store.List(ctx, &model.Role{}, &datastore.ListOptions{FilterOptions: datastore.FilterOptions{
		IsNotExist: []datastore.IsNotExistQueryOption{{Key: keyProject}},
	}})
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entity := range entities {
		role := entity.(*model.Role)
		if role.Name == AdminRole {
			continue
		}
		perms, err := p.listPermPolices(ctx, "", role.Permissions)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(perms, writesToCluster) {
			names = append(names, role.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// writingRolesWithoutTheirGroup lists the writing roles whose group is bound to nothing on the hub.
func (p *rbacServiceImpl) writingRolesWithoutTheirGroup(ctx context.Context) ([]string, error) {
	roles, err := p.writingRoles(ctx)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, role := range roles {
		err := p.KubeClient.Get(utils.AsVelaUXAdmin(ctx), client.ObjectKey{Name: utils.UXRoleGroupPrefix + role}, &rbacv1.ClusterRoleBinding{})
		switch {
		case kerrors.IsNotFound(err):
			missing = append(missing, role)
		case err != nil:
			return nil, err
		}
	}
	return missing, nil
}

// migrateWritingRoleGroups binds each writing role's group to cluster-admin on the hub, which is
// what its members held through kubevela:ux before each role acted in a group of its own.
func migrateWritingRoleGroups(ctx context.Context, p *rbacServiceImpl) error {
	if p.Portal {
		return nil
	}
	missing, err := p.writingRolesWithoutTheirGroup(ctx)
	if err != nil {
		return err
	}
	for _, role := range missing {
		if err := bindGroup(utils.AsVelaUXAdmin(ctx), p.KubeClient, utils.UXRoleGroupPrefix+role, "cluster-admin"); err != nil {
			return err
		}
	}
	return nil
}

// warnWritingRolesWithoutTheirGroup names each role whose members VelaUX lets write to the
// cluster but whose group the cluster grants nothing.
func (p *rbacServiceImpl) warnWritingRolesWithoutTheirGroup(ctx context.Context) {
	missing, err := p.writingRolesWithoutTheirGroup(ctx)
	if err != nil {
		klog.Warningf("could not check the platform roles' groups: %v", err)
		return
	}
	for _, role := range missing {
		klog.Warningf("platform role %s changes the cluster, but its group %s%s is bound to nothing there: bind it to a ClusterRole holding what the role needs",
			role, utils.UXRoleGroupPrefix, role)
	}
}
