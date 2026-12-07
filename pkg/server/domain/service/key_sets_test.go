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
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// setAllows is whether the built-in set name, applied as a key's limit in
// every project, allows action on resource.
func setAllows(t *testing.T, name, resource, action string) bool {
	t.Helper()
	var set *model.PermissionSet
	for _, s := range builtInPermissionSets {
		if s.Name == name {
			set = s
		}
	}
	if set == nil {
		t.Fatalf("no built-in set %s", name)
	}
	ra := &RequestResourceAction{}
	ra.SetResourceWithName(resource, func(string) string { return "" })
	ra.SetActions([]string{action})
	return ra.Match(setPermissions(set, model.AllProjects))
}

// Each permission a key could name before is a built-in set allowing what its
// routes check, and no more.
func TestKeyPermissionsAreBuiltInSets(t *testing.T) {
	app := "project:shop/application:cart"
	for _, c := range []struct {
		set, resource, action string
		want                  bool
	}{
		{"applications-read", app, "detail", true},
		{"applications-read", "project:shop/application:*", "list", true},
		{"applications-read", app + "/component:web", "detail", true},
		{"applications-read", app + "/component:web/trait:scaler", "detail", true},
		{"applications-read", app + "/component:web/trait:*", "list", true},
		{"applications-read", app + "/component:web/trait:scaler", "update", false},
		{"applications-read", app + "/envBinding:prod", "detail", true},
		{"applications-read", app + "/envBinding:prod/record:r1", "list", true},
		{"applications-read", app + "/policy:p", "detail", true},
		{"applications-read", app + "/revision:v1", "detail", true},
		{"applications-read", app + "/source:s", "list", true},
		{"applications-read", app + "/trigger:*", "list", true},
		{"applications-read", app + "/workflow:wf/record:r1", "detail", true},
		{"applications-read", app + "/workflow:wf/record:r1", "resume", false},
		{"applications-read", app + "/workflow:wf/record:r1", "terminate", false},
		{"applications-read", app + "/workflow:wf/record:r1", "rollback", false},
		{"applications-read", app, "update", false},
		{"applications-read", app, "deploy", false},
		{"applications-read", "project:shop/config:db", "detail", false},
		{"projects-read", "project:shop", "detail", true},
		{"projects-read", "project:shop/projectUser:*", "list", false},
		{"clusters-read", "cluster:local", "detail", true},
		{"clusters-read", "cluster:local", "update", false},
		{"definitions-read", "definition:webservice", "detail", true},
		{"definitions-read", "release:r1", "detail", true},
		{"definitions-read", "definition:webservice", "update", false},
		{"addons-read", "addon:fluxcd", "detail", true},
		{"addons-read", "addon:fluxcd", "status", false},
		{"addons-read", "addon:fluxcd", "enable", false},
		{"definitions-write", "definition:webservice", "apply", true},
		{"definitions-write", "release:r1", "create", true},
		{"definitions-write", "release:r1", "update", true},
		{"definitions-write", "definition:webservice", "delete", false},
		{"hubs-read", "hub:eu", "detail", true},
		{"hubs-read", "hub:eu", "update", false},
		{"hubs-write", "hub:eu", "create", true},
		{"hubs-write", "hub:eu", "update", true},
		{"hubs-write", "hub:eu", "join", false},
		{"hubs-delete", "hub:eu", "delete", true},
		{"hubs-join", "hub:*", "join", true},
		{"hubs-join", "hub:eu", "create", false},
	} {
		assert.Equal(t, c.want, setAllows(t, c.set, c.resource, c.action), "%s: %s %s", c.set, c.action, c.resource)
	}
}

// The names keys were made with before still name the same sets.
func TestOldKeyPermissionNamesMapToSets(t *testing.T) {
	assert.Equal(t, "applications-read", KeySetFor(model.KeyReadApplications))
	assert.Equal(t, "hubs-join", KeySetFor(model.KeyJoinHubs))
	assert.Equal(t, "my-own-set", KeySetFor("my-own-set"), "a set's own name is itself")
}

// A key names the permission sets it is limited to; an earlier name is kept as
// the set it stands for, and a set of the admin's own must exist here.
func TestAKeyIsLimitedToNamedSets(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "admin"}))
	sets := &permissionSetServiceImpl{Store: store}
	_, err := sets.CreatePermissionSet(ctx, appReaders)
	require.NoError(t, err)

	key, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal,
		Permissions: []string{model.KeyReadClusters, "app-readers", "applications-read"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"app-readers", "applications-read", "clusters-read"}, key.Permissions)

	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{"nobody-knows"}})
	assert.Equal(t, bcode.ErrPermissionSetNotFound, err, "a set this VelaUX lacks")
	for _, hubs := range []string{"hubs-join", model.KeyJoinHubs} {
		_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{hubs}})
		assert.Equal(t, bcode.ErrServiceKeyPermissions, err, "%s: a hub has no hubs to manage", hubs)
	}
}

// Keys and integration rules stored with the earlier names hold the sets they
// stand for after an upgrade.
func TestUpgradeGivesKeysTheirSets(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.ServiceKey{ID: "k1", Name: "ci", Scope: model.ServiceKeyScopePersonal,
		Permissions: []string{model.KeyReadApplications, model.KeyJoinHubs}}))
	require.NoError(t, store.Add(ctx, &model.TokenIntegration{Name: "github", Rules: []model.TokenRule{
		{ID: "r1", Account: "ci-bot", Permissions: []string{model.KeyReadDefinitions, model.KeyWriteDefinitions}}}}))
	require.NoError(t, (&rbacServiceImpl{Store: store}).migratePermissions(ctx))

	key := &model.ServiceKey{ID: "k1"}
	require.NoError(t, store.Get(ctx, key))
	assert.Equal(t, []string{"applications-read", "hubs-join"}, key.Permissions)
	in := &model.TokenIntegration{Name: "github"}
	require.NoError(t, store.Get(ctx, in))
	assert.Equal(t, []string{"definitions-read", "definitions-write"}, in.Rules[0].Permissions)
}

// Applying a definition's spec is a part of update of its own, so a set may
// allow it without a definition's UI schema or status.
func TestUpdateCoversApply(t *testing.T) {
	ra := &RequestResourceAction{}
	ra.SetResourceWithName("definition:webservice", func(string) string { return "" })
	ra.SetActions([]string{actionApply})
	assert.True(t, ra.Match([]*model.Permission{{Resources: []string{"definition:*"}, Actions: []string{"update"}}}), "a role holding update keeps apply")
	assert.False(t, setAllows(t, "definitions-write", "definition:webservice", "update"), "nor a definition's UI schema or status")
	assert.True(t, setAllows(t, "definitions-write", "definition:webservice", actionApply))
}

// keyCall is whether a key limited to sets, acting as an admin, may take
// action on resource (a resource type with its names as params).
func keyCall(t *testing.T, sets []string, resource string, params map[string]string, action string) (bool, *KeyLimit) {
	t.Helper()
	return keyCallWith(t, sets, nil, resource, params, action)
}

// keyCallWith is keyCall for a key holding rules of its own too.
func keyCallWith(t *testing.T, sets []string, rules []model.PermissionRule, resource string, params map[string]string, action string) (bool, *KeyLimit) {
	t.Helper()
	ctx := context.Background()
	_, rbac, store := permissionSets(t)
	require.NoError(t, store.Add(ctx, &model.Permission{Name: "all", Resources: []string{"*"}, Actions: []string{"*"}}))
	require.NoError(t, store.Add(ctx, &model.Role{Name: "admin", Permissions: []string{"all"}}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "ops", UserRoles: []string{"admin"}}))
	require.NoError(t, store.Add(ctx, &model.PermissionSet{Name: "addon-status", Rules: []model.PermissionRule{{Resources: []string{"addon:*"}, Actions: []string{"status"}}}}))
	ctx = WithKeyLimit(context.WithValue(ctx, &apisv1.CtxKeyUser, "ops"), sets, rules)
	ok, err := rbac.Allows(ctx, resource, func(n string) string { return params[n] }, action)
	require.NoError(t, err)
	return ok, KeyLimitFrom(ctx)
}

// A key does what its account may and one of its sets allows, and no more,
// however much its account holds.
func TestAKeyIsHeldToItsSets(t *testing.T) {
	app := map[string]string{"projectName": "shop", "appName": "cart", "workflowName": "wf", "record": "r1"}
	ok, limit := keyCall(t, []string{"applications-read"}, "application", app, "detail")
	assert.True(t, ok, "reads an application")
	assert.True(t, limit.Passed(), "and the call is marked as checked")
	ok, limit = keyCall(t, []string{"applications-read"}, "application", app, "update")
	assert.False(t, ok, "an admin's key still cannot change it")
	assert.False(t, limit.Passed())
	ok, _ = keyCall(t, []string{"applications-read"}, "application/workflow/record", app, "terminate")
	assert.False(t, ok, "nor stop its workflow")
	ok, _ = keyCall(t, []string{"applications-read"}, "user", map[string]string{"userName": "ops"}, "detail")
	assert.False(t, ok, "nor read users")

	ok, _ = keyCall(t, []string{"addons-read", "addon-status"}, "addon", map[string]string{"addonName": "fluxcd"}, "status")
	assert.True(t, ok, "each set is taken alone: one's deny does not undo another's allow")
	ok, _ = keyCall(t, []string{"gone-since"}, "addon", map[string]string{"addonName": "fluxcd"}, "detail")
	assert.False(t, ok, "a set deleted since allows nothing")
}

func TestEveryUserListsHubs(t *testing.T) {
	_, rbac, _ := permissionSets(t)
	assert.True(t, may(t, rbac, &model.User{Name: "nobody"}, "", "hub:*", "list"), "to pick one")
	assert.False(t, may(t, rbac, &model.User{Name: "nobody"}, "", "hub:eu", "detail"))
}

// Checking a key's access shows its account's roles and sets, and the sets
// the key is held to, each with its rules; a set gone since is marked.
func TestCheckingAKeysAccess(t *testing.T) {
	ctx := context.Background()
	_, rbac, store := permissionSets(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Service: true, UserRoles: []string{"admin"}}))
	require.NoError(t, store.Add(ctx, &model.ServiceKey{ID: "4444444444444444", Scope: model.ServiceKeyScopeService, Account: "ci-bot", Creator: "fionnuala", Permissions: []string{"applications-read", "gone-since"}}))
	require.NoError(t, store.Add(ctx, &model.ServiceKey{ID: "5555555555555555", Scope: model.ServiceKeyScopePersonal, Creator: "fionnuala", Permissions: []string{"projects-read"}}))
	require.NoError(t, store.Add(ctx, &model.ServiceKey{ID: "6666666666666666", Scope: model.ServiceKeyScopePortal, Creator: "fionnuala"}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "fionnuala"}))

	out, err := rbac.KeyEffectivePermissions(ctx, "4444444444444444", "shop")
	require.NoError(t, err)
	assert.Equal(t, "ci-bot", out.Account, "a service key acts as its account")
	assert.Contains(t, out.From, apisv1.PermissionSource{Kind: "role", Name: "admin", Via: "platform"})
	require.Len(t, out.KeySets, 2)
	assert.Equal(t, "applications-read", out.KeySets[0].Name)
	assert.NotEmpty(t, out.KeySets[0].Rules)
	assert.Equal(t, apisv1.KeySetRules{Name: "gone-since", Missing: true}, out.KeySets[1], "allows nothing")

	out, err = rbac.KeyEffectivePermissions(ctx, "5555555555555555", "")
	require.NoError(t, err)
	assert.Equal(t, "fionnuala", out.Account, "a personal key acts as its maker")

	_, err = rbac.KeyEffectivePermissions(ctx, "6666666666666666", "")
	assert.Equal(t, bcode.ErrKeyNotLimited, err, "a portal's key carries the user it names")
	_, err = rbac.KeyEffectivePermissions(ctx, "7777777777777777", "")
	assert.Equal(t, bcode.ErrSubjectNotFound, err)
}

// A list that filters by the account's projects itself is open to a key
// whose sets allow listing that resource, in the project asked or in all.
func TestAKeyListsWhatItsSetsList(t *testing.T) {
	ctx := context.Background()
	_, rbac, store := permissionSets(t)
	require.NoError(t, store.Add(ctx, &model.PermissionSet{Name: "shop-apps", Rules: []model.PermissionRule{{Resources: []string{"project:shop/application:*"}, Actions: []string{"list"}}}}))
	may := func(sets []string, resource, project string) bool {
		ok, err := rbac.KeyMayList(WithKeyLimit(ctx, sets, nil), resource, project)
		require.NoError(t, err)
		return ok
	}
	assert.True(t, may([]string{"applications-read"}, "application", ""))
	assert.True(t, may([]string{"addons-read"}, "addon", ""))
	assert.False(t, may([]string{"addons-read"}, "application", ""))
	assert.True(t, may([]string{"shop-apps"}, "application", "shop"), "in the project it names")
	assert.False(t, may([]string{"shop-apps"}, "application", ""), "but not across every project")
	ok, err := rbac.KeyMayList(ctx, "application", "")
	require.NoError(t, err)
	assert.True(t, ok, "a call without a key is the handler's to filter")
}

// A key's own rules count as one more set: they add what they allow, within
// its account, and their deny holds back only themselves.
func TestAKeysOwnRulesAddToItsSets(t *testing.T) {
	app := map[string]string{"projectName": "shop", "appName": "cart", "workflowName": "wf", "record": "r1"}
	restart := []model.PermissionRule{{Resources: []string{"project:{projectName}/application:*/workflow:*/record:*"}, Actions: []string{"terminate"}}}
	ok, _ := keyCallWith(t, []string{"applications-read"}, restart, "application/workflow/record", app, "terminate")
	assert.True(t, ok, "the key's own rule allows it")
	ok, _ = keyCallWith(t, []string{"applications-read"}, restart, "application", app, "detail")
	assert.True(t, ok, "and its set still reads")
	ok, _ = keyCallWith(t, []string{"applications-read"}, restart, "user", map[string]string{"userName": "ops"}, "detail")
	assert.False(t, ok, "nothing else")
	ok, _ = keyCallWith(t, nil, restart, "application/workflow/record", app, "terminate")
	assert.True(t, ok, "rules alone")
	ok, _ = keyCallWith(t, nil, restart, "application", app, "detail")
	assert.False(t, ok, "hold the key to them")
	ok, _ = keyCallWith(t, nil, restart, "application", map[string]string{"projectName": "shop", "appName": "cart"}, "list")
	assert.False(t, ok)
	ok, err := (&rbacServiceImpl{}).KeyMayList(WithKeyLimit(context.Background(), nil, []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}), "cluster", "")
	require.NoError(t, err)
	assert.True(t, ok, "a list its rules allow")
}

func TestCheckingAKeysAccessShowsItsOwnRules(t *testing.T) {
	ctx := context.Background()
	_, rbac, store := permissionSets(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "fionnuala"}))
	require.NoError(t, store.Add(ctx, &model.ServiceKey{ID: "8888888888888888", Scope: model.ServiceKeyScopePersonal, Creator: "fionnuala",
		Rules: []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}}))
	out, err := rbac.KeyEffectivePermissions(ctx, "8888888888888888", "")
	require.NoError(t, err)
	assert.Empty(t, out.KeySets)
	assert.Equal(t, []apisv1.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}, out.KeyRules)
}
