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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestThePortalSignsAUsersSCIMGroupsForAHub(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := identities(t, nil)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "kilgore", Email: "kilgore@example.com", ScimGroups: []string{"authors"}, SignInGroups: []string{"dev"}}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "eliot", Email: "eliot@example.com"}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "deploys", Service: true}))
	pub, err := svc.PublicKey(ctx)
	require.NoError(t, err)

	tok, err := svc.GroupsFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	c, err := verifyPortalGroups(pub, tok, "key1", time.Now())
	require.NoError(t, err)
	assert.Equal(t, "kilgore@example.com", c.For)
	assert.Equal(t, []string{"authors"}, c.Groups, "only SCIM's groups: the sign-in's travel in the IdP's own token")

	tok, err = svc.GroupsFor(ctx, "eliot", "key1")
	require.NoError(t, err)
	c, err = verifyPortalGroups(pub, tok, "key1", time.Now())
	require.NoError(t, err)
	assert.Empty(t, c.Groups, "in no SCIM group is said too, so leaving one reaches the hub")

	tok, err = svc.GroupsFor(ctx, "deploys", "key1")
	require.NoError(t, err)
	assert.Empty(t, tok, "a service account is in no group")

	_, err = verifyPortalGroups(pub, tok, "key2", time.Now())
	assert.Error(t, err)
}

func TestAGroupsTokenIsNeverAnIdentity(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := identities(t, nil)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "kilgore", Email: "kilgore@example.com", ScimGroups: []string{"authors"}}))
	pub, err := svc.PublicKey(ctx)
	require.NoError(t, err)
	groups, err := svc.GroupsFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	_, err = verifyPortalIdentity(pub, groups, "key1", time.Now())
	assert.Error(t, err, "it names someone, but is not an identity")
	identity, err := svc.IdentityFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	_, err = verifyPortalGroups(pub, identity, "key1", time.Now())
	assert.Error(t, err, "nor is an identity a list of groups")
}

// scimHub is a hub that holds the portal's key, takes platform roles on its
// word as portalRoles says, and maps platform-admins to admin.
func scimHub(t *testing.T, portalRoles string) (*portalTrustServiceImpl, *portalIdentityServiceImpl) {
	t.Helper()
	ctx := context.Background()
	portal, _, _ := identities(t, nil)
	pub, err := portal.PublicKey(ctx)
	require.NoError(t, err)
	hub := trustSvc(t, apisv1.PortalTrust{PortalKey: pub, PortalRoles: portalRoles})
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(&corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: GroupMappingConfigMapName},
		Data:       map[string]string{GroupPlatformRolesConfigMapKey: "platform-admins: [admin]\n"},
	}).Build()
	hub.GroupMapping = &groupMappingServiceImpl{Store: hub.Store, KubeClient: cli}
	return hub, portal
}

// arrive is kilgore's call on the hub, as the portal sends it with their SCIM
// groups, and the ceiling the identity holds it to.
func arrive(t *testing.T, hub *portalTrustServiceImpl, portal *portalIdentityServiceImpl, scimGroups ...string) (*model.User, string, error) {
	t.Helper()
	ctx := context.Background()
	u := &model.User{Name: "kilgore", Email: "kilgore@example.com"}
	if err := portal.Store.Get(ctx, u); err != nil {
		require.NoError(t, portal.Store.Add(ctx, u))
	}
	u.ScimGroups = scimGroups
	require.NoError(t, portal.Store.Put(ctx, u))
	portal.tokens = nil
	identity, err := portal.IdentityFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	groups, err := portal.GroupsFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	user, ceiling, err := hub.Identify(ctx, identity, "key1")
	require.NoError(t, err)
	return user, ceiling, hub.TakeGroups(ctx, user, groups, "key1")
}

func TestAHubTakesTheSCIMGroupsThePortalSigns(t *testing.T) {
	hub, portal := scimHub(t, model.PortalRolesAll)
	user, _, err := arrive(t, hub, portal, "platform-admins", "writers")
	require.NoError(t, err)
	assert.Equal(t, []string{"platform-admins", "writers"}, user.Groups, "both are held; grants match them only as far as the hub takes the portal's word")
	assert.Equal(t, []string{AdminRole}, user.UserRoles, "the group's platform roles, taken where the hub takes all")
	stored := &model.User{Name: user.Name}
	require.NoError(t, hub.Store.Get(context.Background(), stored))
	assert.Equal(t, user.Groups, stored.Groups)

	user, _, err = arrive(t, hub, portal)
	require.NoError(t, err)
	assert.Empty(t, user.Groups, "leaving every group on the portal leaves them here")
	assert.Empty(t, user.UserRoles)
}

func TestAHubTakesPlatformRolesFromPortalGroupsOnlyAsFarAsItTakesThePortalsWord(t *testing.T) {
	for level, admin := range map[string]bool{"": false, model.PortalRolesView: false, model.PortalRolesAll: true} {
		hub, portal := scimHub(t, level)
		user, _, err := arrive(t, hub, portal, "platform-admins")
		require.NoError(t, err, level)
		assert.Equal(t, []string{"platform-admins"}, user.Groups, "the group is held all the same: %q", level)
		assert.Equal(t, admin, slices.Contains(user.UserRoles, AdminRole), "portal roles %q", level)
	}
}

func TestAHubWithoutThePortalsKeyLeavesItsGroupsAlone(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	hub, _ := groupsHub(t, idp)
	portal, _, _ := identities(t, nil)
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "kilgore", Email: "kilgore@example.com", ScimGroups: []string{"platform-admins"}}))
	groups, err := portal.GroupsFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	user, _, err := hub.Identify(ctx, idp.token(t, map[string]interface{}{"email": "kilgore@example.com", "email_verified": true, "groups": []string{"dev"}}), "key1")
	require.NoError(t, err)
	require.NoError(t, hub.TakeGroups(ctx, user, groups, "key1"), "a hub that cannot check the portal's word does not take it, nor refuse the call")
	assert.Equal(t, []string{"dev"}, user.Groups)
	assert.Empty(t, user.UserRoles)
}

func TestAHubRefusesGroupsSignedForSomeoneElse(t *testing.T) {
	ctx := context.Background()
	hub, portal := scimHub(t, model.PortalRolesAll)
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "eliot", Email: "eliot@example.com", ScimGroups: []string{"platform-admins"}}))
	_, _, err := arrive(t, hub, portal)
	require.NoError(t, err)
	theirs, err := portal.GroupsFor(ctx, "eliot", "key1")
	require.NoError(t, err)
	found, err := hub.Store.List(ctx, &model.User{Email: "kilgore@example.com"}, nil)
	require.NoError(t, err)
	require.Len(t, found, 1)
	kilgore := found[0].(*model.User)
	assert.Equal(t, bcode.ErrIdentityInvalid, hub.TakeGroups(ctx, kilgore, theirs, "key1"))
	assert.Equal(t, bcode.ErrIdentityInvalid, hub.TakeGroups(ctx, kilgore, "forged", "key1"))
}

// What the IdP signed is never cut back by what the portal adds.
func TestPortalGroupsNeverTakeAwayWhatTheIdPSigned(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	hub, _ := groupsHub(t, idp)
	portal, _, _ := identities(t, nil)
	pub, err := portal.PublicKey(ctx)
	require.NoError(t, err)
	_, err = hub.UpdatePortalTrust(ctx, apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal", PortalKey: pub, PortalRoles: model.PortalRolesView})
	require.NoError(t, err)
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "kilgore", Email: "kilgore@example.com", ScimGroups: []string{"platform-admins"}}))
	groups, err := portal.GroupsFor(ctx, "kilgore", "key1")
	require.NoError(t, err)
	signIn := func(signInGroups ...string) (*model.User, string) {
		user, ceiling, err := hub.Identify(ctx, idp.token(t, map[string]interface{}{"email": "kilgore@example.com", "email_verified": true, "groups": signInGroups, "nonce": strings.Join(signInGroups, ",")}), "key1")
		require.NoError(t, err)
		require.NoError(t, hub.TakeGroups(ctx, user, groups, "key1"))
		return user, ceiling
	}
	user, ceiling := signIn("dev")
	assert.NotContains(t, user.UserRoles, AdminRole, "admin only on the portal's word, which this hub takes for viewing alone")
	assert.Empty(t, ceiling)
	user, ceiling = signIn("platform-admins")
	assert.Equal(t, []string{AdminRole}, user.UserRoles, "admin through a group the IdP signed")
	assert.Empty(t, ceiling, "and the call is not held back for it")
}

func TestLeavingEveryPortalGroupTakesAwayTheProjectRolesTheyGave(t *testing.T) {
	ctx := context.Background()
	hub, portal := scimHub(t, model.PortalRolesAll)
	withProjectRoles(t, hub, model.PortalRolesAll)
	mapping := hub.GroupMapping.(*groupMappingServiceImpl)
	cm := &corev1.ConfigMap{}
	require.NoError(t, mapping.KubeClient.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, cm))
	cm.Data[GroupMappingConfigMapKey] = "groups:\n  writers: [{project: shop, role: app-developer}]\n"
	require.NoError(t, mapping.KubeClient.Update(ctx, cm))
	require.NoError(t, hub.Store.Add(ctx, &model.Project{Name: "shop"}))
	member := func(name string) bool {
		ok, err := hub.Store.IsExist(ctx, &model.ProjectUser{Username: name, ProjectName: "shop"})
		require.NoError(t, err)
		return ok
	}

	user, _, err := arrive(t, hub, portal, "writers")
	require.NoError(t, err)
	assert.True(t, member(user.Name), "writers gives a role in shop")
	user, _, err = arrive(t, hub, portal)
	require.NoError(t, err)
	assert.False(t, member(user.Name), "in no group, no longer a member of shop")
}
