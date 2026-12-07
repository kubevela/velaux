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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

var errGapKube = errors.New("the API server is unreachable")

// gapMappingFixture is a group mapping service over a fake cluster holding the
// project shop, with the roles app-developer and project-viewer.
func gapMappingFixture(t *testing.T, objs ...client.Object) (*groupMappingServiceImpl, client.Client) {
	t.Helper()
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(objs...).Build()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	require.NoError(t, store.Add(ctx, &model.Project{Name: "shop"}))
	require.NoError(t, store.Add(ctx, &model.Role{Name: "app-developer", Project: "shop"}))
	require.NoError(t, store.Add(ctx, &model.Role{Name: "project-viewer", Project: "shop"}))
	return &groupMappingServiceImpl{Store: store, KubeClient: cli}, cli
}

// gapRBACConfigMap is velaux-rbac-cm with the data given.
func gapRBACConfigMap(data map[string]string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: GroupMappingConfigMapName},
		Data:       data,
	}
}

// gapBrokenKube is a cluster whose every read of a ConfigMap fails.
func gapBrokenKube() client.Client {
	return fake.NewClientBuilder().WithScheme(common2.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*corev1.ConfigMap); ok {
				return errGapKube
			}
			return c.Get(ctx, key, obj, opts...)
		},
	}).Build()
}

// gapFailingStore fails every Get and List of the kind named, and passes the rest on.
type gapFailingStore struct {
	datastore.DataStore
	kind string
}

func (s gapFailingStore) Get(ctx context.Context, e datastore.Entity) error {
	if e.TableName() == s.kind {
		return errGapKube
	}
	return s.DataStore.Get(ctx, e)
}

func (s gapFailingStore) List(ctx context.Context, e datastore.Entity, op *datastore.ListOptions) ([]datastore.Entity, error) {
	if e.TableName() == s.kind {
		return nil, errGapKube
	}
	return s.DataStore.List(ctx, e, op)
}

func TestInitCreatesTheGroupMappingOnlyWhenMissing(t *testing.T) {
	ctx := context.Background()
	g, cli := gapMappingFixture(t)
	require.NoError(t, g.Init(ctx))
	cm := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, cm))
	assert.Equal(t, "{}", cm.Data[GroupMappingConfigMapKey], "an empty mapping maps no one")

	held := gapRBACConfigMap(map[string]string{GroupPlatformRolesConfigMapKey: "ops: [admin]\n"})
	g, cli = gapMappingFixture(t, held)
	require.NoError(t, g.Init(ctx))
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, cm))
	assert.Equal(t, map[string]string{GroupPlatformRolesConfigMapKey: "ops: [admin]\n"}, cm.Data, "an install's mapping is left as it is")
}

func TestInitReportsAClusterItCannotRead(t *testing.T) {
	g := &groupMappingServiceImpl{KubeClient: gapBrokenKube()}
	assert.ErrorIs(t, g.Init(context.Background()), errGapKube)
}

func TestGroupMappingsReadsRefuseAMissingOrMalformedConfigMap(t *testing.T) {
	ctx := context.Background()

	g, _ := gapMappingFixture(t)
	_, err := g.GetGroupMappings(ctx)
	assert.ErrorIs(t, err, bcode.ErrGroupMappingConfigNotFound)

	g, _ = gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "groups: [not, a, map"}))
	_, err = g.GetGroupMappings(ctx)
	assert.ErrorIs(t, err, bcode.ErrGroupMappingInvalidConfig)

	g = &groupMappingServiceImpl{KubeClient: gapBrokenKube()}
	_, err = g.GetGroupMappings(ctx)
	assert.ErrorIs(t, err, errGapKube)
}

func TestAnEmptyGroupMappingMapsNoGroups(t *testing.T) {
	ctx := context.Background()
	for name, data := range map[string]map[string]string{
		"no data":      nil,
		"no groups":    {GroupMappingConfigMapKey: ""},
		"groups unset": {GroupMappingConfigMapKey: "{}"},
	} {
		t.Run(name, func(t *testing.T) {
			g, _ := gapMappingFixture(t, gapRBACConfigMap(data))
			resp, err := g.GetGroupMappings(ctx)
			require.NoError(t, err)
			assert.Empty(t, resp.Groups)
		})
	}
}

func TestAGroupMappingNamingAnUnknownProjectOrRoleIsRefused(t *testing.T) {
	ctx := context.Background()
	g, cli := gapMappingFixture(t)

	_, err := g.UpdateGroupMappings(ctx, apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{
		"dev": {{Project: "nowhere", Role: "app-developer"}},
	}})
	assert.ErrorIs(t, err, bcode.ErrGroupMappingProjectNotExist)

	_, err = g.UpdateGroupMappings(ctx, apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{
		"dev": {{Project: "shop", Role: "admin-of-everything"}},
	}})
	assert.ErrorIs(t, err, bcode.ErrGroupMappingRoleNotExist)

	err = cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, &corev1.ConfigMap{})
	assert.True(t, kerrors.IsNotFound(err), "nothing is written for a refused mapping")
}

func TestAGroupMappingIsNotWrittenWhenItsProjectsCannotBeRead(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t)
	req := apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{"dev": {{Project: "shop", Role: "app-developer"}}}}

	broken := &groupMappingServiceImpl{Store: gapFailingStore{DataStore: g.Store, kind: (&model.Project{}).TableName()}, KubeClient: g.KubeClient}
	_, err := broken.UpdateGroupMappings(ctx, req)
	assert.ErrorIs(t, err, errGapKube)

	broken.Store = gapFailingStore{DataStore: g.Store, kind: (&model.Role{}).TableName()}
	_, err = broken.UpdateGroupMappings(ctx, req)
	assert.ErrorIs(t, err, errGapKube)

	broken = &groupMappingServiceImpl{Store: g.Store, KubeClient: gapBrokenKube()}
	_, err = broken.UpdateGroupMappings(ctx, req)
	assert.ErrorIs(t, err, errGapKube)
}

func TestUpdatingGroupMappingsLeavesThePlatformRolesAlone(t *testing.T) {
	ctx := context.Background()
	g, cli := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupPlatformRolesConfigMapKey: "ops: [admin]\n"}))

	resp, err := g.UpdateGroupMappings(ctx, apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{
		"dev": {{Project: "shop", Role: "app-developer"}},
	}})
	require.NoError(t, err)
	assert.Equal(t, []apisv1.GroupProjectRoleBase{{Project: "shop", Role: "app-developer"}}, resp.Groups["dev"])

	cm := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, cm))
	assert.Equal(t, "ops: [admin]\n", cm.Data[GroupPlatformRolesConfigMapKey], "the UI never writes platform roles")
	got, err := g.GetGroupMappings(ctx)
	require.NoError(t, err)
	assert.Equal(t, resp, got)
}

func TestUpdatingGroupMappingsCreatesTheConfigMapWhenMissing(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t)
	_, err := g.UpdateGroupMappings(ctx, apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{
		"dev": {{Project: "shop", Role: "project-viewer"}},
	}})
	require.NoError(t, err)
	got, err := g.GetGroupMappings(ctx)
	require.NoError(t, err)
	assert.Equal(t, []apisv1.GroupProjectRoleBase{{Project: "shop", Role: "project-viewer"}}, got.Groups["dev"])
}

func TestGroupSyncGivesProjectRolesOnlyForTheUsersOwnGroups(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: `groups:
  dev: [{project: shop, role: app-developer}]
  ops: [{project: shop, role: project-viewer}]
  ghosts: [{project: gone, role: app-developer}]
`}))

	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev", "ghosts", "strangers"}))
	pu := &model.ProjectUser{Username: "nuala", ProjectName: "shop"}
	require.NoError(t, g.Store.Get(ctx, pu))
	assert.Equal(t, []string{"app-developer"}, pu.UserRoles, "not project-viewer: nuala is not in ops")

	exists, err := g.Store.IsExist(ctx, &model.ProjectUser{Username: "nuala", ProjectName: "gone"})
	require.NoError(t, err)
	assert.False(t, exists, "a mapping to a project that does not exist gives nothing")

	require.NoError(t, g.SyncUserGroupMappings(ctx, "cathal", []string{"strangers"}))
	exists, err = g.Store.IsExist(ctx, &model.ProjectUser{Username: "cathal", ProjectName: "shop"})
	require.NoError(t, err)
	assert.False(t, exists, "a user in no mapped group joins no project")
}

func TestGroupSyncAddsToRolesGivenByHand(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "groups:\n  dev: [{project: shop, role: app-developer}]\n"}))
	require.NoError(t, g.Store.Add(ctx, &model.ProjectUser{Username: "nuala", ProjectName: "shop", UserRoles: []string{"project-viewer"}}))

	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}))
	pu := &model.ProjectUser{Username: "nuala", ProjectName: "shop"}
	require.NoError(t, g.Store.Get(ctx, pu))
	assert.ElementsMatch(t, []string{"project-viewer", "app-developer"}, pu.UserRoles)

	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}))
	require.NoError(t, g.Store.Get(ctx, pu))
	assert.ElementsMatch(t, []string{"project-viewer", "app-developer"}, pu.UserRoles, "a second sync changes nothing")
}

func TestGroupSyncWithNothingToMapDoesNothing(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t)
	broken := &groupMappingServiceImpl{Store: g.Store, KubeClient: gapBrokenKube()}
	assert.NoError(t, broken.SyncUserGroupMappings(ctx, "nuala", nil), "no groups: the mapping is not even read")

	assert.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}), "no mapping installed")

	g, _ = gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "{}"}))
	assert.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}), "an empty mapping")
}

func TestGroupSyncReportsAMappingItCannotRead(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "groups: [not, a, map"}))
	assert.ErrorIs(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}), bcode.ErrGroupMappingInvalidConfig)

	broken := &groupMappingServiceImpl{KubeClient: gapBrokenKube()}
	assert.ErrorIs(t, broken.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}), errGapKube)
}

func TestGroupSyncStopsWhenTheStoreCannotBeRead(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "groups:\n  dev: [{project: shop, role: app-developer}]\n"}))

	broken := &groupMappingServiceImpl{Store: gapFailingStore{DataStore: g.Store, kind: (&model.Project{}).TableName()}, KubeClient: g.KubeClient}
	assert.ErrorIs(t, broken.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}), errGapKube)

	broken.Store = gapFailingStore{DataStore: g.Store, kind: (&model.ProjectUser{}).TableName()}
	assert.ErrorIs(t, broken.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}), errGapKube)
}

func TestPlatformRolesFromAMalformedMappingAreRefused(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupPlatformRolesConfigMapKey: "ops: admin: [x"}))
	roles, named, err := g.PlatformRolesFor(ctx, []string{"ops"})
	assert.ErrorIs(t, err, bcode.ErrGroupMappingInvalidConfig)
	assert.Empty(t, roles)
	assert.False(t, named)

	broken := &groupMappingServiceImpl{KubeClient: gapBrokenKube()}
	_, _, err = broken.PlatformRolesFor(ctx, []string{"ops"})
	assert.ErrorIs(t, err, errGapKube)
}

func TestPlatformRolesAreNamedOnlyWhenTheInstallMapsThem(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "{}"}))
	roles, named, err := g.PlatformRolesFor(ctx, []string{"ops"})
	require.NoError(t, err)
	assert.False(t, named, "no platformRoles key: group sync must not touch platform roles")
	assert.Empty(t, roles)

	g, _ = gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupPlatformRolesConfigMapKey: "ops: [admin, viewer]\nsre: [admin]\n"}))
	roles, named, err = g.PlatformRolesFor(ctx, []string{"ops", "sre", "strangers"})
	require.NoError(t, err)
	assert.True(t, named)
	assert.Equal(t, []string{"admin", "viewer"}, roles, "each role once")

	roles, named, err = g.PlatformRolesFor(ctx, []string{"strangers"})
	require.NoError(t, err)
	assert.True(t, named, "the mapping names platform roles, so a user outside it holds none")
	assert.Empty(t, roles)
}

// gapRBACKey names velaux-rbac-cm.
func gapRBACKey() client.ObjectKey {
	return client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}
}

func TestLeavingAGroupTakesAwayTheProjectRolesItGave(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: `groups:
  dev: [{project: shop, role: app-developer}]
  ops: [{project: shop, role: project-viewer}]
`}))
	roles := func() []string {
		pu := &model.ProjectUser{Username: "nuala", ProjectName: "shop"}
		if err := g.Store.Get(ctx, pu); errors.Is(err, datastore.ErrRecordNotExist) {
			return nil
		}
		return pu.UserRoles
	}

	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev", "ops"}))
	assert.ElementsMatch(t, []string{"app-developer", "project-viewer"}, roles())
	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}))
	assert.Equal(t, []string{"app-developer"}, roles(), "leaving ops takes project-viewer away")
	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", nil))
	assert.Nil(t, roles(), "in no mapped group, nuala is no longer a member of shop")
}

func TestLeavingAGroupKeepsProjectRolesGivenByHand(t *testing.T) {
	ctx := context.Background()
	g, _ := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "groups:\n  dev: [{project: shop, role: app-developer}, {project: shop, role: project-viewer}]\n"}))
	require.NoError(t, g.Store.Add(ctx, &model.ProjectUser{Username: "nuala", ProjectName: "shop", UserRoles: []string{"project-viewer"}}))

	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}))
	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{}))
	pu := &model.ProjectUser{Username: "nuala", ProjectName: "shop"}
	require.NoError(t, g.Store.Get(ctx, pu), "a member by hand stays a member")
	assert.Equal(t, []string{"project-viewer"}, pu.UserRoles, "given by hand, though dev gives it too")
}

func TestAGroupMappingChangeMovesTheProjectRolesWithIt(t *testing.T) {
	ctx := context.Background()
	g, cli := gapMappingFixture(t, gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "groups:\n  dev: [{project: shop, role: app-developer}]\n"}))
	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}))

	cm := gapRBACConfigMap(map[string]string{GroupMappingConfigMapKey: "groups:\n  dev: [{project: shop, role: project-viewer}]\n"})
	require.NoError(t, cli.Update(ctx, cm))
	require.NoError(t, g.SyncUserGroupMappings(ctx, "nuala", []string{"dev"}))
	pu := &model.ProjectUser{Username: "nuala", ProjectName: "shop"}
	require.NoError(t, g.Store.Get(ctx, pu))
	assert.Equal(t, []string{"project-viewer"}, pu.UserRoles)
}
