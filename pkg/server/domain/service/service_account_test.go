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
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestAServiceAccountHasNoWayToSignIn(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	sys := systemInfoServiceImpl{Store: store}
	users := &userServiceImpl{Store: store, SysService: sys}

	made, err := users.CreateUser(ctx, apisv1.CreateUserRequest{Name: "ci-bot", Alias: "CI", Service: true, Roles: []string{"admin"}})
	require.NoError(t, err)
	assert.True(t, made.Service)
	stored := &model.User{Name: "ci-bot"}
	require.NoError(t, store.Get(ctx, stored))
	assert.True(t, stored.Service)
	assert.Empty(t, stored.Password)
	assert.Equal(t, []string{"admin"}, stored.UserRoles, "a hub's own account holds whatever roles its admin gives it")

	for _, req := range []apisv1.CreateUserRequest{
		{Name: "bot-a", Service: true, Password: "Passw0rd123"},
		{Name: "bot-b", Service: true, Email: "bot@example.com"},
	} {
		_, err = users.CreateUser(ctx, req)
		assert.Equal(t, bcode.ErrServiceAccountSignIn, err, req.Name)
	}
	_, err = users.UpdateUser(ctx, stored, apisv1.UpdateUserRequest{Password: "Passw0rd123"})
	assert.Equal(t, bcode.ErrServiceAccountSignIn, err)
	_, err = users.UpdateUser(ctx, stored, apisv1.UpdateUserRequest{Email: "bot@example.com"})
	assert.Equal(t, bcode.ErrServiceAccountSignIn, err)

	info, err := sys.Get(ctx)
	require.NoError(t, err)
	info.LoginType = model.LoginTypeDex
	require.NoError(t, store.Put(ctx, info))
	_, err = users.CreateUser(ctx, apisv1.CreateUserRequest{Name: "sso-bot", Service: true})
	assert.NoError(t, err, "made where people sign in through Dex too, as it never signs in")
	_, err = users.CreateUser(ctx, apisv1.CreateUserRequest{Name: "person", Email: "p@example.com", Password: "Passw0rd123"})
	assert.Equal(t, bcode.ErrUserCannotModified, err, "people still come from Dex")

	info.LoginType = model.LoginTypeLocal
	require.NoError(t, store.Put(ctx, info))
	auth := &authenticationServiceImpl{Store: store, SysService: sys, UserService: users}
	_, err = auth.Login(ctx, apisv1.LoginRequest{Username: "ci-bot", Password: "anything1"})
	assert.Equal(t, bcode.ErrServiceAccountSignIn, err)
}

func TestAPortalServiceAccountIsCopiedToEachHubWithNoRoles(t *testing.T) {
	ctx := context.Background()
	portal, _, _ := identities(t, nil)
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))
	tok, err := portal.IdentityFor(ctx, "ci-bot", "key1")
	require.NoError(t, err, "a service account has no email, and needs none")
	pub, err := portal.PublicKey(ctx)
	require.NoError(t, err)
	hub := trustSvc(t, apisv1.PortalTrust{PortalKey: pub})

	user, _, err := hub.Identify(ctx, tok, "key1")
	require.NoError(t, err)
	assert.Equal(t, "ci-bot", user.Name, "the same name as on the portal")
	assert.True(t, user.Service)
	assert.True(t, user.FromPortal)
	assert.Empty(t, user.UserRoles)
	again, _, err := hub.Identify(ctx, tok, "key1")
	require.NoError(t, err)
	assert.Equal(t, "ci-bot", again.Name, "found the second time")

	key, err := portal.signingKey(ctx)
	require.NoError(t, err)
	for name, u := range map[string]*model.User{
		"fionnuala": {Name: "fionnuala", Email: "fionnuala@example.com"},
		"local-bot": {Name: "local-bot", Service: true},
	} {
		require.NoError(t, hub.Store.Add(ctx, u))
		tok, err := signPortalServiceAccount(key, "key1", name, time.Now(), portalIdentityLifetime)
		require.NoError(t, err)
		_, _, err = hub.Identify(ctx, tok, "key1")
		assert.Equal(t, bcode.ErrIdentityNameTaken, err, "%s is not the portal's account, whatever its name", name)
	}

	copied := &model.User{Name: "ci-bot"}
	require.NoError(t, hub.Store.Get(ctx, copied))
	copied.UserRoles = []string{"admin"}
	require.NoError(t, hub.Store.Put(ctx, copied))
	_, ceiling, err := hub.Identify(ctx, tok, "key1")
	require.NoError(t, err)
	assert.Equal(t, PortalCeilingProject, ceiling, "never platform roles on the portal's word")

	forged, err := signPortalIdentity(key, "key1", "ci-bot", "", time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	_, _, err = hub.Identify(ctx, forged, "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a person's token carries an email")
}

func TestNoOneActsAsAServiceAccountByName(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	users := &userServiceImpl{Store: store}
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))
	_, err := users.GetOrCreateActingUser(ctx, "ci-bot")
	assert.Equal(t, bcode.ErrServiceAccountSignIn, err, "only its own keys act as it")
}

func TestAKeyNeverPassesToANewUserOfTheSameName(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com"}))
	svcKey, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "deploys", Scope: model.ServiceKeyScopeService, Account: "ci-bot", Permissions: []string{model.KeyReadApplications}})
	require.NoError(t, err)
	mine, err := svc.CreateServiceKey(ctx, "fionnuala", apisv1.CreateServiceKeyRequest{Name: "mine", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}})
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, svcKey.Key, "10.0.0.1")
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, mine.Key, "10.0.0.1")
	require.NoError(t, err)

	time.Sleep(10 * time.Millisecond)
	for _, name := range []string{"ci-bot", "fionnuala"} {
		require.NoError(t, store.Delete(ctx, &model.User{Name: name}))
		require.NoError(t, store.Add(ctx, &model.User{Name: name, Email: name + "@example.com", UserRoles: []string{"admin"}}))
	}
	_, err = svc.VerifyServiceKey(ctx, svcKey.Key, "10.0.0.1")
	assert.Equal(t, bcode.ErrServiceKeyInvalid, err, "a person named ci-bot is not the account the key was made for")
	_, err = svc.VerifyServiceKey(ctx, mine.Key, "10.0.0.1")
	assert.Equal(t, bcode.ErrServiceKeyInvalid, err, "a new fionnuala is not the one who made the key")
	_, err = svc.RotateServiceKey(ctx, svcKey.ID)
	assert.Equal(t, bcode.ErrServiceKeyInvalid, err, "nor is the key renewed for them")

	require.NoError(t, store.Delete(ctx, &model.User{Name: "ci-bot"}))
	_, err = svc.VerifyServiceKey(ctx, svcKey.Key, "10.0.0.1")
	assert.Equal(t, bcode.ErrServiceKeyInvalid, err, "nor for no one")
}

func TestADisabledUsersKeysAndSignInReachNoHub(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))
	key, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "deploys", Scope: model.ServiceKeyScopeService, Account: "ci-bot", Permissions: []string{model.KeyReadApplications}})
	require.NoError(t, err)
	bot := &model.User{Name: "ci-bot"}
	require.NoError(t, store.Get(ctx, bot))
	bot.Disabled = true
	require.NoError(t, store.Put(ctx, bot))
	_, err = svc.VerifyServiceKey(ctx, key.Key, "10.0.0.1")
	assert.Equal(t, bcode.ErrUserDisabled, err, "on routes with no role check too")

	portal, _, _ := identities(t, nil)
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "off-bot", Service: true, Disabled: true}))
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "sadhbh", Email: "sadhbh@example.com", Disabled: true}))
	for _, name := range []string{"off-bot", "sadhbh"} {
		_, err = portal.IdentityFor(ctx, name, "key1")
		assert.Equal(t, bcode.ErrUserDisabled, err, "the portal vouches to no hub for a disabled %s", name)
	}
}

func TestAnAdminSetsAnAccountsOwnCallLimit(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	users := &userServiceImpl{Store: store, SysService: systemInfoServiceImpl{Store: store}}
	stored := func(name string) *model.User {
		u := &model.User{Name: name}
		require.NoError(t, store.Get(ctx, u))
		return u
	}

	made, err := users.CreateUser(ctx, apisv1.CreateUserRequest{Name: "loader", Service: true, CallLimit: &apisv1.CallLimit{PerSecond: 200, Burst: 400}})
	require.NoError(t, err)
	assert.Equal(t, &apisv1.CallLimit{PerSecond: 200, Burst: 400}, made.CallLimit)
	assert.Equal(t, &model.CallLimit{PerSecond: 200, Burst: 400}, stored("loader").CallLimit)

	_, err = users.UpdateUser(ctx, stored("loader"), apisv1.UpdateUserRequest{Alias: "Loader"})
	require.NoError(t, err)
	assert.NotNil(t, stored("loader").CallLimit, "left alone unless named")

	_, err = users.UpdateUser(ctx, stored("loader"), apisv1.UpdateUserRequest{CallLimit: &apisv1.CallLimit{PerSecond: 0}})
	require.NoError(t, err)
	assert.Equal(t, &model.CallLimit{}, stored("loader").CallLimit, "no limit at all")

	_, err = users.UpdateUser(ctx, stored("loader"), apisv1.UpdateUserRequest{DefaultCallLimit: true})
	require.NoError(t, err)
	assert.Nil(t, stored("loader").CallLimit, "back to the server's")

	for _, bad := range []apisv1.CallLimit{{PerSecond: -1, Burst: 1}, {PerSecond: 5, Burst: 0}, {PerSecond: 5, Burst: -2}} {
		_, err = users.UpdateUser(ctx, stored("loader"), apisv1.UpdateUserRequest{CallLimit: &bad})
		assert.Equal(t, bcode.ErrCallLimitInvalid, err, bad)
	}
}

func TestAJobSignedInOnThePortalActsOnAHubThatPinsItsProvider(t *testing.T) {
	ctx := context.Background()
	ci := newIdP(t)
	portal, _, _ := identities(t, nil)
	require.NoError(t, portal.Store.Add(ctx, &model.User{Name: "deployer", Service: true}))
	pub, err := portal.PublicKey(ctx)
	require.NoError(t, err)
	hub := trustSvc(t, apisv1.PortalTrust{})
	require.NoError(t, hub.Store.Add(ctx, &model.User{Name: "deployer", Service: true, UserRoles: []string{"definition-admin"}}))
	_, err = hub.UpdatePortalTrust(ctx, apisv1.PortalTrust{PortalKey: pub, JobIssuers: []apisv1.JobIssuer{{Issuer: ci.URL, Audience: "velaux"}}, JobAccounts: []string{"deployer"}})
	require.NoError(t, err)

	job := WithJobToken(ctx, ci.token(t, map[string]interface{}{"aud": "velaux", "sub": "repo:acme/defs:ref:refs/heads/main"}))
	tok, err := portal.IdentityFor(job, "deployer", "key1")
	require.NoError(t, err)
	user, ceiling, err := hub.Identify(job, tok, "key1")
	require.NoError(t, err)
	assert.Equal(t, "deployer", user.Name)
	assert.False(t, user.FromPortal, "the hub's own account")
	assert.Equal(t, []string{"definition-admin"}, user.UserRoles)
	assert.Equal(t, "", ceiling)

	next := WithJobToken(ctx, ci.token(t, map[string]interface{}{"aud": "velaux", "sub": "repo:acme/other:ref:refs/heads/main"}))
	tok2, err := portal.IdentityFor(next, "deployer", "key1")
	require.NoError(t, err)
	assert.NotEqual(t, tok, tok2, "each job gets its own note")
	_, _, err = hub.Identify(next, tok, "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "the first job's note, sent with the second's token")

	plain, err := portal.IdentityFor(ctx, "deployer", "key1")
	require.NoError(t, err)
	_, _, err = hub.Identify(ctx, plain, "key1")
	assert.Equal(t, bcode.ErrIdentityNameTaken, err, "without a job, only the portal's own account of that name")
}
