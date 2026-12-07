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
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// groupsHub is a hub that trusts idp and maps platform-admins to admin.
func groupsHub(t *testing.T, idp *fakeIdP) (*portalTrustServiceImpl, *groupMappingServiceImpl) {
	t.Helper()
	svc := trustSvc(t, apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal"})
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(&corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: GroupMappingConfigMapName},
		Data:       map[string]string{GroupPlatformRolesConfigMapKey: "platform-admins: [admin]\n"},
	}).Build()
	groups := &groupMappingServiceImpl{Store: svc.Store, KubeClient: cli}
	svc.GroupMapping = groups
	return svc, groups
}

func TestAHubAppliesItsGroupMappingToThePortalsSSOToken(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := groupsHub(t, idp)
	signIns := 0
	signIn := func(groups ...string) *model.User {
		signIns++ // each sign-in brings a token of its own
		user, ceiling, err := svc.Identify(ctx, idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "groups": groups, "nonce": fmt.Sprint(signIns)}), "key1")
		require.NoError(t, err)
		assert.Empty(t, ceiling, "a verified sign-in is not held to the ceiling")
		stored := &model.User{Name: user.Name}
		require.NoError(t, svc.Store.Get(ctx, stored))
		assert.Equal(t, user.UserRoles, stored.UserRoles, "what the call sees is what is stored")
		return user
	}

	assert.Equal(t, []string{AdminRole}, signIn("platform-admins").UserRoles, "a newcomer in the group arrives as admin")
	assert.Empty(t, signIn("dev").UserRoles, "out of the group, out of admin")
	assert.Equal(t, []string{AdminRole}, signIn("platform-admins").UserRoles)
}

func TestOneTokenIsSyncedOnce(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := groupsHub(t, idp)
	token := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "groups": []string{"platform-admins"}})
	user, _, err := svc.Identify(ctx, token, "key1")
	require.NoError(t, err)

	user.UserRoles, user.GroupPlatformRoles = nil, nil
	require.NoError(t, svc.Store.Put(ctx, user), "a hub admin takes the role away by hand")
	user, _, err = svc.Identify(ctx, token, "key1")
	require.NoError(t, err)
	assert.Empty(t, user.UserRoles, "the same token does not put it back on every call; the next sign-in does")
}

// A token whose groups could not be applied is applied again on its next call.
func TestATokenWhoseSyncFailedIsSyncedAgain(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := groupsHub(t, idp)
	admin, _, err := svc.Identify(ctx, idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "groups": []string{"platform-admins"}, "nonce": "1"}), "key1")
	require.NoError(t, err)
	require.Equal(t, []string{AdminRole}, admin.UserRoles)

	store := svc.Store
	svc.Store = &userPutFails{DataStore: store, left: 1}
	token := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "groups": []string{"dev"}, "nonce": "2"})
	_, _, err = svc.Identify(ctx, token, "key1")
	require.Error(t, err, "the store refuses the change once")
	user, _, err := svc.Identify(ctx, token, "key1")
	require.NoError(t, err)
	assert.Empty(t, user.UserRoles, "out of the group, out of admin, on the token's next call")
}

// userPutFails is a store that refuses the next left puts of a user.
type userPutFails struct {
	datastore.DataStore
	left int
}

func (s *userPutFails) Put(ctx context.Context, entity datastore.Entity) error {
	if _, ok := entity.(*model.User); ok && s.left > 0 {
		s.left--
		return errors.New("store unavailable")
	}
	return s.DataStore.Put(ctx, entity)
}

func TestAPortalSignedCallLeavesGroupRolesAlone(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := groupsHub(t, idp)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, err = svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal", PortalKey: base64.StdEncoding.EncodeToString(pub), PortalRoles: model.PortalRolesAll})
	require.NoError(t, err)
	_, _, err = svc.Identify(ctx, idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "groups": []string{"platform-admins"}}), "key1")
	require.NoError(t, err)

	tok, err := signPortalIdentity(priv, "key1", "fionnuala", "fionnuala@example.com", time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	user, _, err := svc.Identify(ctx, tok, "key1")
	require.NoError(t, err)
	assert.Equal(t, []string{AdminRole}, user.UserRoles, "a portal-signed token says nothing of groups, so it neither grants nor takes away")
}

// Each sign-in keeps the user's groups, which permission set grants to a
// group read, whether or not any group maps to a role.
func TestASignInKeepsTheUsersGroups(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := groupsHub(t, idp)
	stored := func(groups ...string) []string {
		user, _, err := svc.Identify(ctx, idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "groups": groups, "nonce": strings.Join(groups, ",")}), "key1")
		require.NoError(t, err)
		got := &model.User{Name: user.Name}
		require.NoError(t, svc.Store.Get(ctx, got))
		return got.Groups
	}
	assert.Equal(t, []string{"eu-devs", "dev"}, stored("eu-devs", "dev"), "through the portal")
	assert.Equal(t, []string{"us-devs"}, stored("us-devs"), "the latest sign-in's groups replace the last")

	s := newSignIns(t)
	assert.Equal(t, []string{"eu-devs"}, s.ssoSignIn(t, "eu-devs").Groups, "signed in here")
	assert.Empty(t, s.ssoSignIn(t).Groups)
}
