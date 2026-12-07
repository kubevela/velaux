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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// mutRaceStore hands each Add of a user to add, standing in for another call
// that made a user of that name first.
type mutRaceStore struct {
	datastore.DataStore
	add func(ctx context.Context, u *model.User) error
}

func (m *mutRaceStore) Add(ctx context.Context, e datastore.Entity) error {
	if u, ok := e.(*model.User); ok && m.add != nil {
		return m.add(ctx, u)
	}
	return m.DataStore.Add(ctx, e)
}

// mutPortal is a hub trusting a new portal key, and that key.
func mutPortal(t *testing.T) (*portalTrustServiceImpl, ed25519.PrivateKey, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	key := base64.StdEncoding.EncodeToString(pub)
	return trustSvc(t, apisv1.PortalTrust{PortalKey: key}), priv, key
}

// mutSigned is claims signed with key, for key1, from iat lasting life.
func mutSigned(t *testing.T, key ed25519.PrivateKey, iat time.Time, life time.Duration, claims map[string]interface{}) string {
	t.Helper()
	all := map[string]interface{}{"iss": portalIssuer, "aud": "key1", "iat": iat.Unix(), "exp": iat.Add(life).Unix()}
	for k, v := range claims {
		all[k] = v
	}
	tok, err := signPortalClaims(key, all)
	require.NoError(t, err)
	return tok
}

func TestAPersonsIdentityNamingAJobIsRefused(t *testing.T) {
	ctx := context.Background()
	ci := newIdP(t)
	svc, priv, key := mutPortal(t)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "deployer", Service: true, UserRoles: []string{"admin"}}))
	_, err := svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{PortalKey: key, JobIssuers: []apisv1.JobIssuer{{Issuer: ci.URL, Audience: "velaux"}}, JobAccounts: []string{"deployer"}})
	require.NoError(t, err)
	job := ci.token(t, map[string]interface{}{"aud": "velaux"})

	person := mutSigned(t, priv, time.Now(), portalIdentityLifetime, map[string]interface{}{"sub": "deployer", "email": "deployer@example.com", "job": jobHash(job)})
	user, _, err := svc.Identify(WithJobToken(ctx, job), person, "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "only a service account's note names a job")
	assert.Nil(t, user)
}

func TestAJobAccountNoLongerAServiceAccountIsRefused(t *testing.T) {
	ctx := context.Background()
	ci := newIdP(t)
	svc, priv, key := mutPortal(t)
	deployer := &model.User{Name: "deployer", Service: true}
	require.NoError(t, svc.Store.Add(ctx, deployer))
	_, err := svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{PortalKey: key, JobIssuers: []apisv1.JobIssuer{{Issuer: ci.URL, Audience: "velaux"}}, JobAccounts: []string{"deployer"}})
	require.NoError(t, err)
	deployer.Service = false
	require.NoError(t, svc.Store.Put(ctx, deployer))

	job := ci.token(t, map[string]interface{}{"aud": "velaux"})
	note, err := signPortalJob(priv, "key1", "deployer", job, time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	user, _, err := svc.Identify(WithJobToken(ctx, job), note, "key1")
	assert.Equal(t, bcode.ErrIdentityJobAccount, err)
	assert.Nil(t, user)
}

func TestARoleWithAPermissionTheHubCannotReadIsHeldToTheViewCeiling(t *testing.T) {
	ctx := context.Background()
	svc, priv, key := mutPortal(t)
	require.NoError(t, svc.Store.Add(ctx, &model.Role{Name: "ghostly", Permissions: []string{"gone"}}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "aoife", Email: "aoife@example.com", UserRoles: []string{"ghostly"}}))
	_, err := svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{PortalKey: key, PortalRoles: model.PortalRolesView})
	require.NoError(t, err)
	tok, err := signPortalIdentity(priv, "key1", "aoife", "aoife@example.com", time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	_, ceiling, err := svc.Identify(ctx, tok, "key1")
	require.NoError(t, err)
	assert.Equal(t, PortalCeilingView, ceiling)
}

func TestASignInIsRefusedWhileTheProviderCannotBeReached(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	svc := trustSvc(t, apisv1.PortalTrust{Issuer: down.URL, Audience: "velaux-portal"})
	tok := mutJWT(t, map[string]interface{}{"iss": down.URL, "email": "fionnuala@example.com"})
	var user *model.User
	var err error
	require.NotPanics(t, func() { user, _, err = svc.Identify(context.Background(), tok, "key1") })
	assert.Equal(t, bcode.ErrIdentityInvalid, err)
	assert.Nil(t, user)
}

func TestAPortalLimitIsTakenOnlyWhileCurrentAndAsALimit(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	key := base64.StdEncoding.EncodeToString(pub)
	at := time.Unix(1_800_000_000, 0)
	rules := []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}

	both, err := signPortalLimit(priv, "key1", []string{"applications-read"}, rules, at, portalIdentityLifetime)
	require.NoError(t, err)
	c, err := verifyPortalLimit(key, both, "key1", at)
	require.NoError(t, err, "a set and a rule")
	assert.Equal(t, []string{"applications-read"}, c.Sets)
	assert.Len(t, c.Rules, 1)

	limit := func(iat time.Time, life time.Duration, claims map[string]interface{}) string {
		return mutSigned(t, priv, iat, life, claims)
	}
	sets := map[string]interface{}{"use": portalLimitUse, "sets": []string{"applications-read"}}
	for name, c := range map[string]struct {
		token string
		now   time.Time
		ok    bool
	}{
		"an identity naming sets":     {limit(at, portalIdentityLifetime, map[string]interface{}{"sets": []string{"applications-read"}}), at, false},
		"made to last an hour":        {limit(at, time.Hour, sets), at, false},
		"ended":                       {limit(at, portalIdentityLifetime, sets), at.Add(time.Hour), false},
		"at the second it ends":       {limit(at, portalIdentityLifetime, sets), at.Add(portalIdentityLifetime), false},
		"a second before it ends":     {limit(at, portalIdentityLifetime, sets), at.Add(portalIdentityLifetime - time.Second), true},
		"a minute early":              {limit(at, portalIdentityLifetime, sets), at.Add(-time.Minute), true},
		"a minute and a second early": {limit(at, portalIdentityLifetime, sets), at.Add(-time.Minute - time.Second), false},
	} {
		_, err := verifyPortalLimit(key, c.token, "key1", c.now)
		assert.Equal(t, c.ok, err == nil, name)
	}
}

func TestAKeyLimitIsRefusedWhenItCannotBeChecked(t *testing.T) {
	ctx := context.Background()
	svc, priv, _ := mutPortal(t)
	tok, err := signPortalLimit(priv, "key1", []string{"my-own-set"}, nil, time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	store := svc.Store

	svc.Store = mutFaulty(store, "Get", &model.PermissionSet{})
	_, _, err = svc.KeyLimit(ctx, tok, "key1")
	assert.ErrorIs(t, err, errMutFaulty, "a set the hub cannot read")

	var sets []string
	assert.NotPanics(t, func() { sets, _, err = svc.KeyLimit(ctx, "not a token", "key1") })
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a token that is not one")
	assert.Nil(t, sets)

	none := trustSvc(t, apisv1.PortalTrust{})
	assert.NotPanics(t, func() { sets, _, err = none.KeyLimit(ctx, tok, "key1") })
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a hub that trusts no portal key")
	assert.Nil(t, sets)

	unread := &portalTrustServiceImpl{Store: mutFaulty(store, "Get", model.NewPortalTrust())}
	assert.NotPanics(t, func() { sets, _, err = unread.KeyLimit(ctx, tok, "key1") })
	assert.ErrorIs(t, err, errMutFaulty, "a hub that cannot read what it trusts")
	assert.Nil(t, sets)
}

func TestAPortalIdentityIsTakenOnlyWhileCurrentAndAsAnIdentity(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	key := base64.StdEncoding.EncodeToString(pub)
	at := time.Unix(1_800_000_000, 0)
	person := map[string]interface{}{"sub": "muireann", "email": "muireann@example.com"}
	for name, c := range map[string]struct {
		token string
		now   time.Time
		ok    bool
	}{
		"a token for another use":     {mutSigned(t, priv, at, portalIdentityLifetime, map[string]interface{}{"sub": "muireann", "email": "muireann@example.com", "use": "other"}), at, false},
		"at the second it ends":       {mutSigned(t, priv, at, portalIdentityLifetime, person), at.Add(portalIdentityLifetime), false},
		"a second before it ends":     {mutSigned(t, priv, at, portalIdentityLifetime, person), at.Add(portalIdentityLifetime - time.Second), true},
		"a minute early":              {mutSigned(t, priv, at, portalIdentityLifetime, person), at.Add(-time.Minute), true},
		"a minute and a second early": {mutSigned(t, priv, at, portalIdentityLifetime, person), at.Add(-time.Minute - time.Second), false},
		"an account named badly":      {mutSigned(t, priv, at, portalIdentityLifetime, map[string]interface{}{"sub": "Not A Name", "svc": true}), at, false},
		"an account named well":       {mutSigned(t, priv, at, portalIdentityLifetime, map[string]interface{}{"sub": "ci-bot", "svc": true}), at, true},
	} {
		_, err := verifyPortalIdentity(key, c.token, "key1", c.now)
		assert.Equal(t, c.ok, err == nil, name)
	}
}

func TestAUserNameIsTwoToTheMostCharacters(t *testing.T) {
	assert.False(t, validUserName("a"))
	assert.True(t, validUserName("ab"))
	assert.True(t, validUserName(strings.Repeat("a", datastore.PrimaryKeyMaxLength)))
	assert.False(t, validUserName(strings.Repeat("a", datastore.PrimaryKeyMaxLength+1)))
	assert.False(t, validUserName("A!"))
}

func TestAPortalServiceAccountMadeByAnotherCallIsFound(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	store := svc.Store
	svc.Store = &mutRaceStore{DataStore: store, add: func(ctx context.Context, u *model.User) error {
		require.NoError(t, store.Add(ctx, u))
		return datastore.ErrRecordExist
	}}
	user, err := svc.portalServiceAccount(ctx, "builder")
	require.NoError(t, err)
	assert.Equal(t, "builder", user.Name)
	assert.True(t, user.FromPortal)
}

func TestAPortalServiceAccountIsRefusedWhenTheStoreFails(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	store := svc.Store
	for call, s := range map[string]datastore.DataStore{"Get": mutFaulty(store, "Get", &model.User{}), "Add": mutFaulty(store, "Add", &model.User{})} {
		svc.Store = s
		user, err := svc.portalServiceAccount(ctx, "builder")
		assert.ErrorIs(t, err, errMutFaulty, call)
		assert.Nil(t, user, call)
	}
}

func TestEveryoneThePortalSendsGetsAName(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	a, err := svc.portalUserID(ctx, "aoife@example.com", false)
	require.NoError(t, err)
	b, err := svc.portalUserID(ctx, "bronagh@example.com", false)
	require.NoError(t, err)
	assert.NotEqual(t, a, b, "a name is worked out from the email")
}

func TestNobodyIsMadeWhenTheStoreFails(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	store := svc.Store
	for name, s := range map[string]datastore.DataStore{
		"the install id": mutFaulty(store, "List", &model.SystemInfo{}),
		"the users":      mutFaulty(store, "List", &model.User{}),
	} {
		svc.Store = s
		var user *model.User
		var err error
		require.NotPanics(t, func() { user, err = svc.userByEmail(ctx, "aoife@example.com") }, name)
		assert.ErrorIs(t, err, errMutFaulty, name)
		assert.Nil(t, user, name)
	}
}

func TestAPortalUserIsFoundWhateverTheCaseOfTheirEmail(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	first, err := svc.userByEmail(ctx, "Dubhaltach@Example.com")
	require.NoError(t, err)
	again, err := svc.userByEmail(ctx, "dubhaltach@example.com")
	require.NoError(t, err)
	assert.Equal(t, first.Name, again.Name)
}

func TestANewcomerMadeByAnotherCallIsFoundAndNoOneElse(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	store := svc.Store
	svc.Store = &mutRaceStore{DataStore: store, add: func(ctx context.Context, u *model.User) error {
		require.NoError(t, store.Add(ctx, u))
		return datastore.ErrRecordExist
	}}
	user, err := svc.userByEmail(ctx, "aoife@example.com")
	require.NoError(t, err, "another call made them first")
	assert.Equal(t, "aoife@example.com", user.Email)

	svc.Store = &mutRaceStore{DataStore: store, add: func(ctx context.Context, u *model.User) error {
		require.NoError(t, store.Add(ctx, &model.User{Name: u.Name, Email: "someone-else@example.com"}))
		return datastore.ErrRecordExist
	}}
	user, err = svc.userByEmail(ctx, "bronagh@example.com")
	assert.ErrorIs(t, err, datastore.ErrRecordExist, "the name went to someone else meanwhile")
	assert.Nil(t, user)
}

func TestAPortalVisitorLeavesTheHubsAdminSetupOpen(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	_, err := svc.userByEmail(ctx, "aoife@example.com")
	require.NoError(t, err)

	users := &userServiceImpl{Store: svc.Store}
	configured, err := users.AdminConfigured(ctx)

	require.NoError(t, err)
	assert.False(t, configured.Configured, "someone signed in through the portal with no roles is no admin, and the hub still needs one")
}

func TestAPortalVisitorMadeAdminClosesTheSetup(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := mutPortal(t)
	visitor, err := svc.userByEmail(ctx, "aoife@example.com")
	require.NoError(t, err)
	visitor.UserRoles = []string{AdminRole}
	require.NoError(t, svc.Store.Put(ctx, visitor))

	configured, err := (&userServiceImpl{Store: svc.Store}).AdminConfigured(ctx)

	require.NoError(t, err)
	assert.True(t, configured.Configured, "the setup page would otherwise let anyone make themselves admin")
}
