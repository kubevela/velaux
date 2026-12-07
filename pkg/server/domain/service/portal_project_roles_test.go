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
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// shopRoles gives project shop a role that writes (app-developer) and one
// that only reads (shop-reader), and maps the group writers to the first and
// readers to the second.
func shopRoles(t *testing.T, hub *portalTrustServiceImpl) {
	t.Helper()
	ctx := context.Background()
	mapping := hub.GroupMapping.(*groupMappingServiceImpl)
	cm := &corev1.ConfigMap{}
	require.NoError(t, mapping.KubeClient.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, cm))
	cm.Data[GroupMappingConfigMapKey] = "groups:\n  writers: [{project: shop, role: app-developer}]\n  readers: [{project: shop, role: shop-reader}]\n"
	require.NoError(t, mapping.KubeClient.Update(ctx, cm))
	require.NoError(t, hub.Store.Add(ctx, &model.Project{Name: "shop"}))
	for _, e := range []datastore.Entity{
		&model.Permission{Name: "app-management", Project: "shop", Resources: []string{"project:shop/application:*/*"}, Actions: []string{"*"}},
		&model.Permission{Name: "app-view", Project: "shop", Resources: []string{"project:shop/application:*/*"}, Actions: []string{"detail", "list"}},
		&model.Role{Name: "app-developer", Project: "shop", Permissions: []string{"app-view", "app-management"}},
		&model.Role{Name: "shop-reader", Project: "shop", Permissions: []string{"app-view"}},
	} {
		require.NoError(t, hub.Store.Add(ctx, e))
	}
}

// withProjectRoles sets how far hub takes project roles on the portal's word.
func withProjectRoles(t *testing.T, hub *portalTrustServiceImpl, level string) {
	t.Helper()
	ctx := context.Background()
	trust, err := hub.GetPortalTrust(ctx)
	require.NoError(t, err)
	trust.PortalProjectRoles = level
	_, err = hub.UpdatePortalTrust(ctx, *trust)
	require.NoError(t, err)
}

func shopRolesOf(t *testing.T, hub *portalTrustServiceImpl, user string) []string {
	t.Helper()
	pu := &model.ProjectUser{Username: user, ProjectName: "shop"}
	if err := hub.Store.Get(context.Background(), pu); err != nil {
		return nil
	}
	return pu.UserRoles
}

func TestAHubTakesProjectRolesFromPortalGroupsOnlyAsFarAsItTakesThePortalsWord(t *testing.T) {
	for level, want := range map[string][]string{
		"":                    nil,
		model.PortalRolesView: {"shop-reader"},
		model.PortalRolesAll:  {"app-developer", "shop-reader"},
	} {
		hub, portal := scimHub(t, "")
		shopRoles(t, hub)
		withProjectRoles(t, hub, level)
		user, _, err := arrive(t, hub, portal, "writers", "readers")
		require.NoError(t, err, level)
		assert.ElementsMatch(t, want, shopRolesOf(t, hub, user.Name), "project roles on the portal's word: %q", level)
	}
}

func TestAHubRefusesProjectRolesItDoesNotKnow(t *testing.T) {
	hub, _ := scimHub(t, "")
	trust, err := hub.GetPortalTrust(context.Background())
	require.NoError(t, err)
	trust.PortalProjectRoles = "most"
	_, err = hub.UpdatePortalTrust(context.Background(), *trust)
	assert.Error(t, err)
}

// A group the IdP signed gives its project roles whatever the hub takes on
// the portal's word.
func TestProjectRolesFromAGroupTheIdPSignedAreTakenWhole(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	hub, _ := groupsHub(t, idp)
	shopRoles(t, hub)
	user, _, err := hub.Identify(ctx, idp.token(t, map[string]interface{}{"email": "kilgore@example.com", "email_verified": true, "groups": []string{"writers"}}), "key1")
	require.NoError(t, err)
	assert.Equal(t, []string{"app-developer"}, shopRolesOf(t, hub, user.Name))
}

// Portal groups a hub holds from an earlier call give nothing more when the
// user next signs in through the IdP than they did through the portal.
func TestALaterSignInTakesNothingMoreFromPortalGroupsThanThePortalsWord(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	hub, _ := groupsHub(t, idp)
	shopRoles(t, hub)
	portal, _, _ := identities(t, nil)
	pub, err := portal.PublicKey(ctx)
	require.NoError(t, err)
	_, err = hub.UpdatePortalTrust(ctx, apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal", PortalKey: pub})
	require.NoError(t, err)
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "kilgore", Email: "kilgore@example.com", ScimGroups: []string{"platform-admins", "writers"}}))
	groups, err := portal.GroupsFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	signIn := func(nonce string) *model.User {
		user, _, err := hub.Identify(ctx, idp.token(t, map[string]interface{}{"email": "kilgore@example.com", "email_verified": true, "groups": []string{"dev"}, "nonce": nonce}), "key1")
		require.NoError(t, err)
		require.NoError(t, hub.TakeGroups(ctx, user, groups, "key1"))
		return user
	}
	signIn("first")
	user := signIn("second")
	assert.NotContains(t, user.UserRoles, AdminRole, "admin only on the portal's word, which this hub does not take")
	assert.Empty(t, shopRolesOf(t, hub, user.Name), "nor project roles")
}
