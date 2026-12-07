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
)

// serviceKeyCall is whether a service key for the admin account deployer,
// made by creator and held to definitions-write, may apply a definition.
func serviceKeyCall(t *testing.T, creator *model.User) bool {
	t.Helper()
	ctx := context.Background()
	_, rbac, store := permissionSets(t)
	require.NoError(t, store.Add(ctx, &model.Permission{Name: "all", Resources: []string{"*"}, Actions: []string{"*"}}))
	require.NoError(t, store.Add(ctx, &model.Role{Name: "admin", Permissions: []string{"all"}}))
	require.NoError(t, store.Add(ctx, &model.Permission{Name: "definition-view", Resources: []string{"definition:*"}, Actions: []string{"list", "detail"}}))
	require.NoError(t, store.Add(ctx, &model.Role{Name: "viewer", Permissions: []string{"definition-view"}}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "deployer", Service: true, UserRoles: []string{"admin"}}))
	if creator != nil {
		require.NoError(t, store.Add(ctx, creator))
	}
	ctx = WithKeyLimit(context.WithValue(ctx, &apisv1.CtxKeyUser, "deployer"), []string{"definitions-write"}, nil)
	ctx = WithKeyCreator(ctx, "eliot")
	ok, err := rbac.Allows(ctx, "definition", func(n string) string { return map[string]string{"definitionName": "webservice"}[n] }, "apply")
	require.NoError(t, err)
	return ok
}

// A service account's key does no more than whoever made it may do.
func TestAServiceKeyIsHeldToItsCreator(t *testing.T) {
	assert.True(t, serviceKeyCall(t, &model.User{Name: "eliot", UserRoles: []string{"admin"}}), "made by an admin, it does what its account and sets allow")
	assert.False(t, serviceKeyCall(t, &model.User{Name: "eliot", UserRoles: []string{"viewer"}}), "made by a viewer, it cannot write, though its account and sets could")
	assert.False(t, serviceKeyCall(t, &model.User{Name: "eliot", UserRoles: []string{"admin"}, Disabled: true}), "nor once its creator is disabled")
	assert.False(t, serviceKeyCall(t, nil), "nor once its creator is gone")
}

// makerKeyCall is whether a personal key made by user eliot, an admin in
// group platform, held to sets, may do action on a definition, with machine
// access holding readOnly.
func makerKeyCall(t *testing.T, readOnly model.MachineAccess, sets []string, action string) bool {
	t.Helper()
	ctx := context.Background()
	_, rbac, store := permissionSets(t)
	require.NoError(t, store.Add(ctx, &model.Permission{Name: "all", Resources: []string{"*"}, Actions: []string{"*"}}))
	require.NoError(t, store.Add(ctx, &model.Role{Name: "admin", Permissions: []string{"all"}}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "eliot", UserRoles: []string{"admin"}, Groups: []string{"platform"}}))
	access := model.NewMachineAccess()
	access.ReadOnlyUsers, access.ReadOnlyGroups = readOnly.ReadOnlyUsers, readOnly.ReadOnlyGroups
	require.NoError(t, store.Add(ctx, access))
	ctx = WithKeyLimit(context.WithValue(ctx, &apisv1.CtxKeyUser, "eliot"), sets, nil)
	ctx = WithKeyCreator(ctx, "eliot")
	ok, err := rbac.Allows(ctx, "definition", func(n string) string { return map[string]string{"definitionName": "webservice"}[n] }, action)
	require.NoError(t, err)
	return ok
}

// Keys made by the users and groups machine access names may only read.
func TestKeysOfReadOnlyMakersOnlyRead(t *testing.T) {
	sets := []string{"definitions-read", "definitions-write"}
	assert.True(t, makerKeyCall(t, model.MachineAccess{}, sets, "apply"), "a key writes where nobody is read-only")
	assert.False(t, makerKeyCall(t, model.MachineAccess{ReadOnlyUsers: []string{"eliot"}}, sets, "apply"), "not when its maker is named")
	assert.False(t, makerKeyCall(t, model.MachineAccess{ReadOnlyGroups: []string{"platform"}}, sets, "apply"), "nor when a group of theirs is")
	assert.True(t, makerKeyCall(t, model.MachineAccess{ReadOnlyUsers: []string{"eliot"}}, sets, "detail"), "it still reads")
	assert.True(t, makerKeyCall(t, model.MachineAccess{ReadOnlyGroups: []string{"others"}}, sets, "apply"), "a group they are not in leaves it alone")
}

// Machine access keeps whose keys may only read, trimmed, without blanks or
// repeats, and leaves the rest of it alone.
func TestMachineAccessKeepsWhoseKeysOnlyRead(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	access := &machineAccessServiceImpl{Store: store}
	got, err := access.UpdateMachineAccess(ctx, apisv1.MachineAccess{Globs: true, ReadOnlyUsers: []string{" eliot ", "", "eliot"}, ReadOnlyGroups: []string{"contractors"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"eliot"}, got.ReadOnlyUsers)
	assert.Equal(t, []string{"contractors"}, got.ReadOnlyGroups)
	got, err = access.GetMachineAccess(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"eliot"}, got.ReadOnlyUsers)
	assert.Equal(t, []string{"contractors"}, got.ReadOnlyGroups)
	assert.True(t, got.Globs)
}
