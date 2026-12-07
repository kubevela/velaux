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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// residentHub is an EU hub that takes, through its portal, only people in
// one of required.
func residentHub(t *testing.T, idp *fakeIdP, required ...string) (*portalTrustServiceImpl, ed25519.PrivateKey) {
	t.Helper()
	svc, _ := groupsHub(t, idp)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, err = svc.UpdatePortalTrust(context.Background(), apisv1.PortalTrust{
		Issuer: idp.URL, Audience: "velaux-portal", PortalKey: base64.StdEncoding.EncodeToString(pub), RequiredGroups: required,
	})
	require.NoError(t, err)
	return svc, priv
}

func TestAHubTakesOnlyMembersOfItsRequiredGroups(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := residentHub(t, idp, "eu-access", "eu-contractors")

	_, _, err := svc.Identify(ctx, viaConnector(t, idp, "dubhaltach@example.com", "okta", "us-access", "platform-admins"), "key1")
	var refused *bcode.Bcode
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, bcode.ErrIdentityGroups.BusinessCode, refused.BusinessCode)
	for _, g := range []string{"eu-access", "eu-contractors"} {
		assert.NotContains(t, refused.Message, g, "the refusal never tells an outsider which group to get into")
	}
	assert.Zero(t, usersWithEmail(t, svc, "dubhaltach@example.com"), "and the hub keeps no record of them")

	user, _, err := svc.Identify(ctx, viaConnector(t, idp, "sadhbh@example.com", "okta", "eu-contractors", "platform-admins"), "key1")
	require.NoError(t, err, "one of the groups is enough")
	assert.Equal(t, []string{AdminRole}, user.UserRoles, "and the group mapping still decides roles")
}

func TestAHubWithNoRequiredGroupsTakesAnyone(t *testing.T) {
	idp := newIdP(t)
	svc, _ := residentHub(t, idp)
	_, _, err := svc.Identify(context.Background(), viaConnector(t, idp, "dubhaltach@example.com", "okta"), "key1")
	assert.NoError(t, err)
}

func TestRequiredGroupsRefuseThePortalsPasswordUsers(t *testing.T) {
	idp := newIdP(t)
	svc, priv := residentHub(t, idp, "eu-access")
	tok, err := signPortalIdentity(priv, "key1", "muireann", "muireann@example.com", time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	_, _, err = svc.Identify(context.Background(), tok, "key1")
	var refused *bcode.Bcode
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, bcode.ErrIdentityGroups.BusinessCode, refused.BusinessCode, "they carry no groups")
	assert.Zero(t, usersWithEmail(t, svc, "muireann@example.com"))
}

func TestRequiredGroupsLeaveServiceAccountsAlone(t *testing.T) {
	idp := newIdP(t)
	svc, priv := residentHub(t, idp, "eu-access")
	tok, err := signPortalServiceAccount(priv, "key1", "deploys", time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	user, _, err := svc.Identify(context.Background(), tok, "key1")
	require.NoError(t, err)
	assert.Empty(t, user.UserRoles, "a hub admin still has to grant it roles")
}

func TestTheInstallOwnsTheRequiredGroups(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := residentHub(t, idp)
	svc.installGroups = []string{"eu-access"}
	require.NoError(t, svc.Init(ctx))
	got, err := svc.GetPortalTrust(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"eu-access"}, got.RequiredGroups)
	assert.True(t, got.GroupsSetByInstall)
	assert.False(t, got.ConnectorsSetByInstall, "each list is locked on its own")

	got.AllowedConnectors = []string{"okta"}
	_, err = svc.UpdatePortalTrust(ctx, *got)
	assert.NoError(t, err, "the rest of the trust still changes")
	got.RequiredGroups = nil
	_, err = svc.UpdatePortalTrust(ctx, *got)
	assert.Equal(t, bcode.ErrPortalTrustSetByInstall, err)
}

func TestRequiredGroupsNameGroups(t *testing.T) {
	idp := newIdP(t)
	svc, _ := residentHub(t, idp)
	_, err := svc.UpdatePortalTrust(context.Background(), apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal", RequiredGroups: []string{" "}})
	assert.Equal(t, bcode.ErrPortalTrustInvalid, err)
}
