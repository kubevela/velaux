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

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// fencedHub is an EU hub behind a portal whose Dex has okta-eu and okta-us.
func fencedHub(t *testing.T, idp *fakeIdP, allowed ...string) (*portalTrustServiceImpl, ed25519.PrivateKey) {
	t.Helper()
	svc, _ := groupsHub(t, idp)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, err = svc.UpdatePortalTrust(context.Background(), apisv1.PortalTrust{
		Issuer: idp.URL, Audience: "velaux-portal", PortalKey: base64.StdEncoding.EncodeToString(pub), AllowedConnectors: allowed,
	})
	require.NoError(t, err)
	return svc, priv
}

func viaConnector(t *testing.T, idp *fakeIdP, email, connector string, groups ...string) string {
	t.Helper()
	return idp.token(t, map[string]interface{}{"email": email, "email_verified": true, "sub": dexSubject("u-"+email, connector), "groups": groups})
}

func usersWithEmail(t *testing.T, svc *portalTrustServiceImpl, email string) int {
	t.Helper()
	found, err := svc.Store.List(context.Background(), &model.User{Email: email}, nil)
	require.NoError(t, err)
	return len(found)
}

func TestAHubTakesPortalSignInsOnlyFromItsConnectors(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := fencedHub(t, idp, "okta-eu")

	_, _, err := svc.Identify(ctx, viaConnector(t, idp, "dubhaltach@us.example.com", "okta-us", "platform-admins"), "key1")
	assert.Equal(t, bcode.ErrIdentityConnector, err, "a US sign-in is refused on the EU hub")
	assert.Zero(t, usersWithEmail(t, svc, "dubhaltach@us.example.com"), "and leaves no record of them there")

	user, _, err := svc.Identify(ctx, viaConnector(t, idp, "sadhbh@eu.example.com", "okta-eu", "platform-admins"), "key1")
	require.NoError(t, err)
	assert.Equal(t, []string{AdminRole}, user.UserRoles, "an EU sign-in is taken, groups and all")
}

func TestAnEmptyConnectorListTakesAnySignIn(t *testing.T) {
	idp := newIdP(t)
	svc, _ := fencedHub(t, idp)
	_, _, err := svc.Identify(context.Background(), viaConnector(t, idp, "dubhaltach@us.example.com", "okta-us"), "key1")
	assert.NoError(t, err)
}

func TestThePortalsOwnPasswordUsersCountAsLocal(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	for _, c := range []struct {
		allowed []string
		taken   bool
	}{{[]string{"okta-eu"}, false}, {[]string{"okta-eu", dexPasswordConnector}, true}} {
		svc, priv := fencedHub(t, idp, c.allowed...)
		tok, err := signPortalIdentity(priv, "key1", "muireann", "muireann@example.com", time.Now(), portalIdentityLifetime)
		require.NoError(t, err)
		_, _, err = svc.Identify(ctx, tok, "key1")
		if c.taken {
			assert.NoError(t, err, "%v", c.allowed)
		} else {
			assert.Equal(t, bcode.ErrIdentityConnector, err, "%v", c.allowed)
			assert.Zero(t, usersWithEmail(t, svc, "muireann@example.com"))
		}
	}
}

func TestTheInstallOwnsTheConnectorList(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := fencedHub(t, idp)
	svc.installConnectors = []string{"okta-eu"}
	require.NoError(t, svc.Init(ctx))
	got, err := svc.GetPortalTrust(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"okta-eu"}, got.AllowedConnectors)
	assert.True(t, got.ConnectorsSetByInstall)

	got.Audience = "velaux"
	_, err = svc.UpdatePortalTrust(ctx, *got)
	assert.NoError(t, err, "the rest of the trust still changes")
	got.AllowedConnectors = nil
	_, err = svc.UpdatePortalTrust(ctx, *got)
	assert.Equal(t, bcode.ErrPortalTrustSetByInstall, err)
}

func TestAConnectorListNamesConnectors(t *testing.T) {
	idp := newIdP(t)
	svc, _ := fencedHub(t, idp)
	_, err := svc.UpdatePortalTrust(context.Background(), apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal", AllowedConnectors: []string{""}})
	assert.Equal(t, bcode.ErrPortalTrustInvalid, err)
}
