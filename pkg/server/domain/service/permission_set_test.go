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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func permissionSets(t *testing.T) (*permissionSetServiceImpl, *rbacServiceImpl, datastore.DataStore) {
	t.Helper()
	_, store := serviceKeys(t)
	return &permissionSetServiceImpl{Store: store}, &rbacServiceImpl{Store: store}, store
}

var appReaders = apisv1.PermissionSetRequest{
	Name: "app-readers", Alias: "App readers",
	Rules: []apisv1.PermissionRule{
		{Resources: []string{"project:{projectName}/application:*"}, Actions: []string{"detail", "list"}},
		{Resources: []string{"definition:*"}, Actions: []string{"list"}},
	},
}

// may is whether rbac lets user take action on resource, as a route would
// ask with the given project.
func may(t *testing.T, rbac *rbacServiceImpl, user *model.User, project, resource, action string) bool {
	t.Helper()
	perms, err := rbac.GetUserPermissions(context.Background(), user, project, true)
	require.NoError(t, err)
	ra := &RequestResourceAction{}
	ra.SetResourceWithName(resource, func(string) string { return "" })
	ra.SetActions([]string{action})
	return ra.Match(perms)
}

func TestAPermissionSetGrantedInAProjectAppliesThereAlone(t *testing.T) {
	ctx := context.Background()
	sets, rbac, store := permissionSets(t)
	vic := &model.User{Name: "vic"}
	require.NoError(t, store.Add(ctx, vic))
	_, err := sets.CreatePermissionSet(ctx, appReaders)
	require.NoError(t, err)
	_, err = sets.Grant(ctx, "app-readers", "shop", "admin", apisv1.GrantSubject{Kind: model.GrantToUser, Name: "vic"})
	require.NoError(t, err)

	assert.True(t, may(t, rbac, vic, "shop", "project:shop/application:cart", "detail"))
	assert.False(t, may(t, rbac, vic, "shop", "project:shop/application:cart", "delete"))
	assert.False(t, may(t, rbac, vic, "bank", "project:bank/application:ledger", "detail"), "granted in shop alone")
	assert.False(t, may(t, rbac, vic, "shop", "definition:webservice", "list"),
		"a grant in one project carries none of the set's platform rules")
}

func TestAPermissionSetGrantedInEveryProject(t *testing.T) {
	ctx := context.Background()
	sets, rbac, store := permissionSets(t)
	ci := &model.User{Name: "ci", Service: true}
	devs := &model.User{Name: "dana", Groups: []string{"eu-devs"}}
	other := &model.User{Name: "olly", Groups: []string{"us-devs"}}
	for _, u := range []*model.User{ci, devs, other} {
		require.NoError(t, store.Add(ctx, u))
	}
	_, err := sets.CreatePermissionSet(ctx, appReaders)
	require.NoError(t, err)
	_, err = sets.Grant(ctx, "app-readers", model.AllProjects, "admin", apisv1.GrantSubject{Kind: model.GrantToGroup, Name: "eu-devs"})
	require.NoError(t, err)
	_, err = sets.Grant(ctx, "app-readers", model.AllProjects, "admin", apisv1.GrantSubject{Kind: model.GrantToServiceAccount, Name: "ci"})
	require.NoError(t, err)

	for _, u := range []*model.User{devs, ci} {
		assert.True(t, may(t, rbac, u, "shop", "project:shop/application:cart", "detail"), u.Name)
		assert.True(t, may(t, rbac, u, "bank", "project:bank/application:ledger", "list"), u.Name)
		assert.True(t, may(t, rbac, u, "", "definition:webservice", "list"), "%s: a grant in every project carries platform rules", u.Name)
	}
	assert.False(t, may(t, rbac, other, "shop", "project:shop/application:cart", "detail"), "another group")
	assert.False(t, may(t, rbac, &model.User{Name: "ci"}, "shop", "project:shop/application:cart", "detail"),
		"a person named like the service account is not it")
}

func TestEditingASetChangesEveryGrant(t *testing.T) {
	ctx := context.Background()
	sets, rbac, store := permissionSets(t)
	vic := &model.User{Name: "vic"}
	require.NoError(t, store.Add(ctx, vic))
	_, err := sets.CreatePermissionSet(ctx, appReaders)
	require.NoError(t, err)
	_, err = sets.Grant(ctx, "app-readers", "shop", "admin", apisv1.GrantSubject{Kind: model.GrantToUser, Name: "vic"})
	require.NoError(t, err)

	wider := appReaders
	wider.Rules = []apisv1.PermissionRule{{Resources: []string{"project:{projectName}/application:*"}, Actions: []string{"*"}}}
	_, err = sets.UpdatePermissionSet(ctx, "app-readers", wider)
	require.NoError(t, err)
	assert.True(t, may(t, rbac, vic, "shop", "project:shop/application:cart", "delete"))
}

func TestPermissionSetRefusals(t *testing.T) {
	ctx := context.Background()
	sets, _, _ := permissionSets(t)
	_, err := sets.CreatePermissionSet(ctx, appReaders)
	require.NoError(t, err)

	_, err = sets.Grant(ctx, "nobody-knows", "shop", "admin", apisv1.GrantSubject{Kind: model.GrantToUser, Name: "vic"})
	assert.Equal(t, bcode.ErrPermissionSetNotFound, err, "a grant naming a set this VelaUX lacks is refused")
	_, err = sets.Grant(ctx, "app-readers", "shop", "admin", apisv1.GrantSubject{Kind: "robot", Name: "vic"})
	assert.Equal(t, bcode.ErrInvalidGrant, err)
	_, err = sets.Grant(ctx, "app-readers", "", "admin", apisv1.GrantSubject{Kind: model.GrantToUser, Name: "vic"})
	assert.Equal(t, bcode.ErrInvalidGrant, err, "a grant names a project, or every project")
	_, err = sets.CreatePermissionSet(ctx, apisv1.PermissionSetRequest{Name: "empty"})
	assert.Equal(t, bcode.ErrInvalidPermissionSet, err, "a set holds at least one rule")
	_, err = sets.CreatePermissionSet(ctx, appReaders)
	assert.Equal(t, bcode.ErrPermissionSetExists, err)

	grant, err := sets.Grant(ctx, "app-readers", "shop", "admin", apisv1.GrantSubject{Kind: model.GrantToUser, Name: "vic"})
	require.NoError(t, err)
	assert.Equal(t, bcode.ErrPermissionSetGranted, sets.DeletePermissionSet(ctx, "app-readers"), "a set in use stays")
	assert.Equal(t, bcode.ErrGrantNotFound, sets.Revoke(ctx, "app-readers", grant.ID, "bank"), "revoked only in its own project")
	assert.Equal(t, bcode.ErrGrantNotFound, sets.Revoke(ctx, "other", grant.ID, ""), "revoked only from its own set")
	require.NoError(t, sets.Revoke(ctx, "app-readers", grant.ID, "shop"))
	require.NoError(t, sets.DeletePermissionSet(ctx, "app-readers"))
}

func TestBuiltInPermissionSets(t *testing.T) {
	ctx := context.Background()
	sets, _, _ := permissionSets(t)
	require.NoError(t, sets.Init(ctx))
	require.NoError(t, sets.Init(ctx), "seeding twice changes nothing")
	list, err := sets.ListPermissionSets(ctx)
	require.NoError(t, err)
	names := map[string]bool{}
	for _, s := range list {
		names[s.Name] = s.BuiltIn
	}
	assert.Equal(t, map[string]bool{"health-reader": true, "catalog-reader": true, "schema-reader": true,
		"applications-read": true, "projects-read": true, "clusters-read": true, "definitions-read": true, "addons-read": true,
		"definitions-write": true, "hubs-read": true, "hubs-write": true, "hubs-delete": true, "hubs-join": true}, names)

	_, err = sets.UpdatePermissionSet(ctx, "health-reader", apisv1.PermissionSetRequest{Name: "health-reader", Rules: appReaders.Rules})
	assert.Equal(t, bcode.ErrPermissionSetBuiltIn, err)
	assert.Equal(t, bcode.ErrPermissionSetBuiltIn, sets.DeletePermissionSet(ctx, "health-reader"))
}

func TestPermissionActionsListWhatRoutesCheck(t *testing.T) {
	_, rbac, _ := permissionSets(t)
	rbac.CheckPerm("config", actionDetail) // as the config detail route does
	byResource := map[string]apisv1.PermissionAction{}
	for _, a := range rbac.ListPermissionActions() {
		byResource[a.Resource] = a
	}
	assert.Contains(t, byResource["project:{projectName}/config:{configName}"].Actions, actionProperties,
		"properties is checked inside handlers, and listed all the same")
	assert.Contains(t, byResource["config:*"].Actions, actionProperties)
	assert.Equal(t, detailParts, byResource["config:*"].Implies[actionDetail], "detail lists what it covers")
}

// Effective permissions name each role and set that applies, and where it
// came from.
func TestEffectivePermissionsSayWhereEachComesFrom(t *testing.T) {
	ctx := context.Background()
	sets, rbac, store := permissionSets(t)
	for _, e := range []datastore.Entity{
		&model.Permission{Name: "cluster-view", Resources: []string{"cluster:*"}, Actions: []string{"detail", "list"}},
		&model.Role{Name: "viewer", Permissions: []string{"cluster-view"}},
		&model.Project{Name: "shop"},
		&model.Permission{Project: "shop", Name: "env-view", Resources: []string{"project:shop/environment:*"}, Actions: []string{"list"}},
		&model.Role{Project: "shop", Name: "env-viewer", Permissions: []string{"env-view"}},
		&model.User{Name: "dana", UserRoles: []string{"viewer"}, Groups: []string{"eu-devs"}},
		&model.ProjectUser{ProjectName: "shop", Username: "dana", UserRoles: []string{"env-viewer"}},
	} {
		require.NoError(t, store.Add(ctx, e))
	}
	_, err := sets.CreatePermissionSet(ctx, appReaders)
	require.NoError(t, err)
	_, err = sets.Grant(ctx, "app-readers", model.AllProjects, "admin", apisv1.GrantSubject{Kind: model.GrantToGroup, Name: "eu-devs"})
	require.NoError(t, err)

	got, err := rbac.EffectivePermissions(ctx, apisv1.GrantSubject{Kind: model.GrantToUser, Name: "dana"}, "shop")
	require.NoError(t, err)
	assert.ElementsMatch(t, []apisv1.PermissionSource{
		{Kind: "role", Name: "viewer", Via: "platform"},
		{Kind: "role", Name: "env-viewer", Via: "project", Project: "shop"},
		{Kind: "permissionSet", Name: "app-readers", Via: "group:eu-devs", Project: model.AllProjects},
	}, got.From)
	resources := map[string]bool{}
	for _, r := range got.Rules {
		for _, res := range r.Resources {
			resources[res] = true
		}
	}
	for _, want := range []string{"cluster:*", "project:shop/environment:*", "project:*/application:*", "definition:*"} {
		assert.True(t, resources[want], want)
	}

	group, err := rbac.EffectivePermissions(ctx, apisv1.GrantSubject{Kind: model.GrantToGroup, Name: "eu-devs"}, "shop")
	require.NoError(t, err)
	assert.Equal(t, []apisv1.PermissionSource{{Kind: "permissionSet", Name: "app-readers", Via: "group:eu-devs", Project: model.AllProjects}}, group.From,
		"a group holds what is granted to it, not its members' roles")

	_, err = rbac.EffectivePermissions(ctx, apisv1.GrantSubject{Kind: model.GrantToUser, Name: "nobody"}, "")
	assert.Equal(t, bcode.ErrSubjectNotFound, err)
}

func TestDetailStillReachesAnAddonsStatus(t *testing.T) {
	ra := &RequestResourceAction{}
	ra.SetResourceWithName("addon:fluxcd", func(string) string { return "" })
	ra.SetActions([]string{actionStatus})
	assert.True(t, ra.Match([]*model.Permission{{Resources: []string{"addon:*"}, Actions: []string{actionDetail}}}),
		"a role holding addon detail keeps its status")
}

// An environment's status and resources are actions of their own, which
// detail already covers, so whoever reads an environment's detail keeps them.
func TestDetailCoversAnEnvironmentsStatusAndResources(t *testing.T) {
	on := func(actions ...string) []*model.Permission {
		return []*model.Permission{{Resources: []string{"project:shop/application:cart/envBinding:*"}, Actions: actions}}
	}
	may := func(policies []*model.Permission, action string) bool {
		r := &RequestResourceAction{}
		r.SetResourceWithName("project:shop/application:cart/envBinding:prod", func(string) string { return "" })
		r.SetActions([]string{action})
		return r.Match(policies)
	}
	for _, action := range []string{"status", "resources"} {
		assert.True(t, may(on("detail"), action), "detail covers %s", action)
	}
	assert.True(t, may(on("status"), "status"))
	assert.False(t, may(on("status"), "resources"), "status alone is not the resources")
	assert.False(t, may(on("status"), "detail"), "nor the detail")
}
