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
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/config"
	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/clients"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// deadKubeconfig is a kubeconfig no request ever reaches: the service
// constructors read one but contact no cluster.
const deadKubeconfig = `apiVersion: v1
kind: Config
clusters: [{name: dead, cluster: {server: "https://127.0.0.1:1"}}]
users: [{name: dead, user: {token: dead}}]
contexts: [{name: dead, context: {cluster: dead, user: dead}}]
current-context: dead
`

func initialisedData(mode string) []string {
	c := config.NewConfig()
	c.Mode = mode
	InitServiceBean(*c)
	var got []string
	for _, d := range needInitData {
		got = append(got, fmt.Sprintf("%T", d))
	}
	sort.Strings(got)
	return got
}

func TestPortalInitialisesOnlyItsOwnData(t *testing.T) {
	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, os.WriteFile(kubeconfig, []byte(deadKubeconfig), 0o600))
	t.Setenv("KUBECONFIG", kubeconfig)
	require.NoError(t, clients.SetKubeConfig(*config.NewConfig()))

	defer initialisedData(config.ModeHub)
	assert.Equal(t, []string{"*service.authenticationServiceImpl", "*service.permissionSetServiceImpl", "*service.rbacServiceImpl", "*service.systemInfoServiceImpl", "*service.userServiceImpl"}, initialisedData(config.ModePortal),
		"a portal has no clusters, targets, addons or plugins of its own; its first admin may come from a Secret, and its Dex client secret is its own")
	assert.Len(t, initialisedData(config.ModeHub), 14)
}

func TestPortalModeReachesTheUserService(t *testing.T) {
	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, os.WriteFile(kubeconfig, []byte(deadKubeconfig), 0o600))
	t.Setenv("KUBECONFIG", kubeconfig)
	require.NoError(t, clients.SetKubeConfig(*config.NewConfig()))
	portalOf := func(mode string) bool {
		c := config.NewConfig()
		c.Mode = mode
		for _, b := range InitServiceBean(*c) {
			if u, ok := b.(*userServiceImpl); ok {
				return u.Portal
			}
		}
		t.Fatal("no user service")
		return false
	}
	defer initialisedData(config.ModeHub)
	assert.True(t, portalOf(config.ModePortal))
	assert.False(t, portalOf(config.ModeHub))
}

func TestPortalAdminSetupMakesNoProject(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	users := &userServiceImpl{Store: store, Portal: true, SysService: &systemInfoServiceImpl{Store: store}}

	res, err := users.InitAdmin(ctx, apisv1.InitAdminRequest{Name: "admin", Password: "VelaUX12345", Email: "admin@example.com"})
	require.NoError(t, err)
	assert.True(t, res.Success)

	admin := &model.User{Name: "admin"}
	require.NoError(t, store.Get(ctx, admin))
	assert.Equal(t, []string{AdminRole}, admin.UserRoles)
	for _, kind := range []datastore.Entity{&model.Project{}, &model.Env{}, &model.Target{}} {
		n, err := store.Count(ctx, kind, nil)
		require.NoError(t, err)
		assert.Zero(t, n, "a portal has no %T: projects live on the hubs", kind)
	}
}
