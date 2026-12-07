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
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	jose "gopkg.in/go-jose/go-jose.v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// fakeIdP is a login provider: discovery, its signing key, and ID tokens.
// fakeIdP is a login provider that, as Dex does, takes each refresh token
// once and tells clients to keep its keys for hours.
type fakeIdP struct {
	*httptest.Server
	mu          sync.Mutex
	key         *rsa.PrivateKey
	kid         string
	refresh     string
	refreshes   int
	keyFetches  int
	idTokenLife time.Duration
}

// rotate signs from now on with a new key, publishing only that one.
func (idp *fakeIdP) rotate(t *testing.T) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	idp.mu.Lock()
	defer idp.mu.Unlock()
	idp.key, idp.kid = key, idp.kid+"'"
}

func newIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	idp := &fakeIdP{key: key, kid: "k1", refresh: "refresh-0", idTokenLife: 3 * time.Hour}
	idp.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"issuer": idp.URL, "jwks_uri": idp.URL + "/keys",
				"authorization_endpoint": idp.URL + "/auth", "token_endpoint": idp.URL + "/token",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			idp.mu.Lock()
			if r.PostFormValue("refresh_token") != idp.refresh {
				idp.mu.Unlock()
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_request","error_description":"Refresh token is invalid or has already been claimed by another client."}`))
				return
			}
			idp.refreshes++
			n := idp.refreshes
			idp.refresh = fmt.Sprintf("refresh-%d", n)
			life := idp.idTokenLife
			idp.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token": "at", "token_type": "bearer", "refresh_token": fmt.Sprintf("refresh-%d", n),
				"id_token": idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "n": n, "exp": time.Now().Add(life).Unix()}),
			})
		case "/keys":
			idp.mu.Lock()
			idp.keyFetches++
			pub, kid := idp.key.PublicKey, idp.kid
			idp.mu.Unlock()
			w.Header().Set("Cache-Control", "max-age=21600")
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &pub, KeyID: kid, Algorithm: "RS256", Use: "sig"}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(idp.Close)
	return idp
}

func (idp *fakeIdP) token(t *testing.T, claims map[string]interface{}) string {
	t.Helper()
	base := map[string]interface{}{"iss": idp.URL, "aud": "velaux-portal", "sub": "CglmaW9ubnVhbGESBGxkYXA", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
	for k, v := range claims {
		base[k] = v
	}
	idp.mu.Lock()
	key, kid := idp.key, idp.kid
	idp.mu.Unlock()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: kid}}, nil)
	require.NoError(t, err)
	body, err := json.Marshal(base)
	require.NoError(t, err)
	jws, err := signer.Sign(body)
	require.NoError(t, err)
	s, err := jws.CompactSerialize()
	require.NoError(t, err)
	return s
}

func trustSvc(t *testing.T, trust apisv1.PortalTrust) *portalTrustServiceImpl {
	t.Helper()
	_, store := serviceKeys(t)
	svc := &portalTrustServiceImpl{Store: store}
	_, err := svc.UpdatePortalTrust(context.Background(), trust)
	require.NoError(t, err)
	return svc
}

func TestIdentityFromTheLoginProvider(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc := trustSvc(t, apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal"})
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", UserRoles: []string{"admin"}}))

	user, _, err := svc.Identify(ctx, idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true}), "key1")
	require.NoError(t, err)
	assert.Equal(t, "fionnuala", user.Name, "the hub's user with that email, whatever the portal calls them")
	assert.Equal(t, []string{"admin"}, user.UserRoles, "a verified sign-in may be a hub admin")

	user, _, err = svc.Identify(ctx, idp.token(t, map[string]interface{}{"email": "fiachra.o@example.com", "email_verified": true}), "key1")
	require.NoError(t, err)
	assert.Regexp(t, `^portal-[0-9a-f]{12}$`, user.Name, "someone new is made a user, with a name that says nothing of them")
	again, _, err := svc.Identify(ctx, idp.token(t, map[string]interface{}{"email": "fiachra.o@example.com", "email_verified": true, "nonce": "again"}), "key1")
	require.NoError(t, err)
	assert.Equal(t, user.Name, again.Name, "and found again by email")
	assert.Empty(t, user.UserRoles, "with no roles")
	assert.Equal(t, "fiachra.o@example.com", user.Email)

	for name, claims := range map[string]map[string]interface{}{
		"another audience":    {"email": "fionnuala@example.com", "email_verified": true, "aud": "someone-else"},
		"expired":             {"email": "fionnuala@example.com", "email_verified": true, "exp": time.Now().Add(-time.Minute).Unix()},
		"an unverified email": {"email": "fionnuala@example.com", "email_verified": false},
		"no email":            {"email_verified": true},
	} {
		_, _, err := svc.Identify(ctx, idp.token(t, claims), "key1")
		assert.Equal(t, bcode.ErrIdentityInvalid, err, name)
	}

	other := newIdP(t)
	_, _, err = svc.Identify(ctx, other.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true}), "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a provider the hub does not trust")
}

func TestHubFollowsTheProviderChangingItsKeys(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc := trustSvc(t, apisv1.PortalTrust{Issuer: idp.URL, Audience: "velaux-portal"})
	signedIn := func() string {
		return idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true})
	}
	_, _, err := svc.Identify(ctx, signedIn(), "key1")
	require.NoError(t, err)

	idp.rotate(t)
	svc.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	_, _, err = svc.Identify(ctx, signedIn(), "key1")
	assert.NoError(t, err, "a token signed with a key the hub has not seen has the hub read the provider's keys again")
	fetches := idp.keyFetches

	other := newIdP(t)
	other.kid = "k9"
	for i := 0; i < 5; i++ {
		_, _, err = svc.Identify(ctx, other.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "iss": idp.URL}), "key1")
		assert.Equal(t, bcode.ErrIdentityInvalid, err, "a forged token is refused")
	}
	assert.LessOrEqual(t, idp.keyFetches-fetches, 1, "and reads the provider's keys at most once a minute")
}

func TestIdentitySignedByThePortal(t *testing.T) {
	ctx := context.Background()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	svc := trustSvc(t, apisv1.PortalTrust{PortalKey: base64.StdEncoding.EncodeToString(pub)})
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "admin", Email: "admin@example.com", UserRoles: []string{"admin"}}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "muireann", Email: "muireann@example.com"}))
	sign := func(keyID, email string, now time.Time, lifetime time.Duration, with ed25519.PrivateKey) string {
		tok, err := signPortalIdentity(with, keyID, "someone", email, now, lifetime)
		require.NoError(t, err)
		return tok
	}

	user, _, err := svc.Identify(ctx, sign("key1", "muireann@example.com", time.Now(), portalIdentityLifetime, priv), "key1")
	require.NoError(t, err)
	assert.Equal(t, "muireann", user.Name)

	admin, ceiling, err := svc.Identify(ctx, sign("key1", "admin@example.com", time.Now(), portalIdentityLifetime, priv), "key1")
	require.NoError(t, err)
	assert.Equal(t, "admin", admin.Name)
	assert.Equal(t, PortalCeilingProject, ceiling, "the portal's own word is never enough for a hub admin's platform roles")

	_, _, err = svc.Identify(ctx, sign("key2", "muireann@example.com", time.Now(), portalIdentityLifetime, priv), "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a token for another key, so another hub")
	_, _, err = svc.Identify(ctx, sign("key1", "muireann@example.com", time.Now().Add(-10*time.Minute), portalIdentityLifetime, priv), "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "expired")
	_, _, err = svc.Identify(ctx, sign("key1", "muireann@example.com", time.Now(), time.Hour, priv), "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "made to last longer than portalIdentityLifetime")
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	_, _, err = svc.Identify(ctx, sign("key1", "muireann@example.com", time.Now(), portalIdentityLifetime, other), "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "signed by another key")
}

// A newcomer's first calls arrive together, so each works out the same name
// for them, and one makes them while the rest find them.
func TestAPortalUsersNameIsTheSameForEveryCall(t *testing.T) {
	ctx := context.Background()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	svc := trustSvc(t, apisv1.PortalTrust{PortalKey: base64.StdEncoding.EncodeToString(pub)})
	first, err := svc.portalUserID(ctx, "Dubhaltach@example.com", false)
	require.NoError(t, err)
	second, err := svc.portalUserID(ctx, "dubhaltach@example.com", false)
	require.NoError(t, err)
	assert.Equal(t, first, second)
	assert.NotContains(t, first, "dubhaltach")

	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: first, Email: "someone-else@example.org"}))
	tok, err := signPortalIdentity(priv, "key1", "dubhaltach", "dubhaltach@example.com", time.Now(), portalIdentityLifetime)
	require.NoError(t, err)
	user, _, err := svc.Identify(ctx, tok, "key1")
	require.NoError(t, err)
	assert.NotEqual(t, first, user.Name, "a name taken by someone with another email")
	assert.Regexp(t, `^portal-[0-9a-f]{24}$`, user.Name)
	assert.Equal(t, "dubhaltach@example.com", user.Email)
}

// A portal reads several things from a hub at once, so a newcomer's first
// calls arrive together.
func TestANewcomersCallsAtOnceAllGetThem(t *testing.T) {
	ctx := context.Background()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	svc := trustSvc(t, apisv1.PortalTrust{PortalKey: base64.StdEncoding.EncodeToString(pub)})
	tok, err := signPortalIdentity(priv, "key1", "sadhbh", "sadhbh@example.com", time.Now(), portalIdentityLifetime)
	require.NoError(t, err)

	const calls = 8
	names := make(chan string, calls)
	errs := make(chan error, calls)
	var start, done sync.WaitGroup
	start.Add(1)
	for i := 0; i < calls; i++ {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			user, _, err := svc.Identify(ctx, tok, "key1")
			if err != nil {
				errs <- err
				return
			}
			names <- user.Name
		}()
	}
	start.Done()
	done.Wait()
	close(names)
	close(errs)
	for err := range errs {
		assert.NoError(t, err)
	}
	seen := map[string]bool{}
	for n := range names {
		seen[n] = true
	}
	assert.Len(t, seen, 1, "one user, whichever call made it")
}

func TestPortalTrustRefusesABadKey(t *testing.T) {
	_, store := serviceKeys(t)
	svc := &portalTrustServiceImpl{Store: store}
	_, err := svc.UpdatePortalTrust(context.Background(), apisv1.PortalTrust{PortalKey: "bm90IGEga2V5"})
	assert.Equal(t, bcode.ErrPortalTrustInvalid, err)
	_, err = svc.UpdatePortalTrust(context.Background(), apisv1.PortalTrust{Issuer: "https://dex.example.com"})
	assert.Equal(t, bcode.ErrPortalTrustInvalid, err, "an issuer needs the audience the portal's tokens carry")
}

func TestAHubMayTakePlatformRolesOnThePortalsWord(t *testing.T) {
	ctx := context.Background()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	key := base64.StdEncoding.EncodeToString(pub)
	svc := trustSvc(t, apisv1.PortalTrust{PortalKey: key})
	for _, p := range []*model.Permission{
		{Name: "global-definition-view", Resources: []string{"definition:*"}, Actions: []string{"detail", "list"}, Effect: "Allow"},
		{Name: "cluster-view", Resources: []string{"cluster:*/*"}, Actions: []string{"detail", "list"}, Effect: "Allow"},
		{Name: "config-view", Resources: []string{"config:*/*"}, Actions: []string{"detail", "list"}, Effect: "Allow"},
		{Name: "project-everything-view", Resources: []string{"project:*/*"}, Actions: []string{"detail", "list"}, Effect: "Allow"},
		{Name: "global-definition-management", Resources: []string{"definition:*"}, Actions: []string{"*"}, Effect: "Allow"},
		{Name: "no-cloudshell", Resources: []string{"cloudshell"}, Actions: []string{"*"}, Effect: "Deny"},
		{Name: "admin", Resources: []string{"*:*"}, Actions: []string{"*"}, Effect: "Allow"},
	} {
		require.NoError(t, svc.Store.Add(ctx, p))
	}
	for _, r := range []*model.Role{
		{Name: "portal-reader", Permissions: []string{"global-definition-view", "cluster-view", "no-cloudshell"}},
		{Name: "config-reader", Permissions: []string{"config-view"}},
		{Name: "project-reader", Permissions: []string{"project-everything-view"}},
		{Name: "definition-admin", Permissions: []string{"global-definition-management"}},
		{Name: "admin", Permissions: []string{"admin"}},
	} {
		require.NoError(t, svc.Store.Add(ctx, r))
	}
	for name, roles := range map[string][]string{"reader": {"portal-reader"}, "configs": {"config-reader"}, "projects": {"project-reader"}, "writer": {"definition-admin"}, "boss": {"admin"}} {
		require.NoError(t, svc.Store.Add(ctx, &model.User{Name: name, Email: name + "@example.com", UserRoles: roles}))
	}
	as := func(name string) string {
		tok, err := signPortalIdentity(priv, "key1", name, name+"@example.com", time.Now(), portalIdentityLifetime)
		require.NoError(t, err)
		user, ceiling, err := svc.Identify(ctx, tok, "key1")
		require.NoError(t, err, name)
		assert.Equal(t, name, user.Name)
		return ceiling
	}
	set := func(level string) {
		_, err := svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{PortalKey: key, PortalRoles: level})
		require.NoError(t, err)
	}

	for _, u := range []string{"reader", "configs", "writer", "boss"} {
		assert.Equal(t, PortalCeilingProject, as(u), "off: "+u+" acts on project roles alone")
	}

	set(model.PortalRolesView)
	assert.Equal(t, "", as("reader"), "only views definitions and clusters, so is taken whole")
	assert.Equal(t, PortalCeilingView, as("configs"), "views configs, which hold secrets")
	assert.Equal(t, PortalCeilingView, as("projects"), "views all of a project, its configs and secrets among it")
	assert.Equal(t, PortalCeilingView, as("writer"), "changes definitions")
	assert.Equal(t, PortalCeilingView, as("boss"))

	set(model.PortalRolesAll)
	for _, u := range []string{"reader", "configs", "writer", "boss"} {
		assert.Equal(t, "", as(u), "all: "+u)
	}

	_, err = svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{PortalKey: key, PortalRoles: "some"})
	assert.Equal(t, bcode.ErrPortalTrustInvalid, err)
	got, err := svc.GetPortalTrust(ctx)
	require.NoError(t, err)
	assert.Equal(t, model.PortalRolesAll, got.PortalRoles)
}

func TestAJobThroughThePortalActsAsTheAccountTheHubAllows(t *testing.T) {
	ctx := context.Background()
	ci := newIdP(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	svc := trustSvc(t, apisv1.PortalTrust{})
	for _, u := range []*model.User{
		{Name: "deployer", Service: true, UserRoles: []string{"admin"}},
		{Name: "fionnuala", Email: "fionnuala@example.com"},
		{Name: "bystander", Service: true},
	} {
		require.NoError(t, svc.Store.Add(ctx, u))
	}
	_, err = svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{
		PortalKey:   base64.StdEncoding.EncodeToString(pub),
		JobIssuers:  []apisv1.JobIssuer{{Issuer: ci.URL, Audience: "velaux"}},
		JobAccounts: []string{"deployer"},
	})
	require.NoError(t, err)
	job := ci.token(t, map[string]interface{}{"aud": "velaux", "sub": "repo:acme/defs:ref:refs/heads/main"})
	note := func(account, forJob string) string {
		tok, err := signPortalJob(priv, "key1", account, forJob, time.Now(), portalIdentityLifetime)
		require.NoError(t, err)
		return tok
	}
	as := func(identity, jobToken string) (*model.User, string, error) {
		c := ctx
		if jobToken != "" {
			c = WithJobToken(ctx, jobToken)
		}
		return svc.Identify(c, identity, "key1")
	}

	user, ceiling, err := as(note("deployer", job), job)
	require.NoError(t, err)
	assert.Equal(t, "deployer", user.Name, "the hub's own account, as the portal's rule maps the job")
	assert.Equal(t, "", ceiling, "the provider proved the job, so its roles count whole")

	_, _, err = as(note("deployer", job), "")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a note for a job, with no job token")
	other := ci.token(t, map[string]interface{}{"aud": "velaux", "sub": "repo:acme/other:ref:refs/heads/main"})
	_, _, err = as(note("deployer", job), other)
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a note for another job's token")
	stale := ci.token(t, map[string]interface{}{"aud": "velaux", "exp": time.Now().Add(-time.Minute).Unix()})
	_, _, err = as(note("deployer", stale), stale)
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "the job token has ended")
	elsewhere := ci.token(t, map[string]interface{}{"aud": "someone-else"})
	_, _, err = as(note("deployer", elsewhere), elsewhere)
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "the job token is for another audience")

	_, _, err = as(note("bystander", job), job)
	assert.Equal(t, bcode.ErrIdentityJobAccount, err, "an account the hub does not let the portal map jobs to")
	_, _, err = as(note("fionnuala", job), job)
	assert.Equal(t, bcode.ErrIdentityJobAccount, err, "a person")

	unknown := newIdP(t)
	theirs := unknown.token(t, map[string]interface{}{"aud": "velaux"})
	user, ceiling, err = as(note("builder", theirs), theirs)
	require.NoError(t, err, "an issuer this hub does not pin: the portal's word, as for any portal account")
	assert.Equal(t, "builder", user.Name)
	assert.True(t, user.FromPortal, "the portal's account of that name, never the hub's own")
	assert.Equal(t, "", ceiling, "it has no platform roles to hold")
}

func TestAHubPinsJobIssuersAndAccounts(t *testing.T) {
	ctx := context.Background()
	svc := trustSvc(t, apisv1.PortalTrust{})
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "deployer", Service: true}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com"}))
	for name, req := range map[string]apisv1.PortalTrust{
		"an issuer that is not https": {JobIssuers: []apisv1.JobIssuer{{Issuer: "http://ci.example.com", Audience: "velaux"}}},
		"no audience":                 {JobIssuers: []apisv1.JobIssuer{{Issuer: "https://ci.example.com"}}},
		"a name no user may have":     {JobAccounts: []string{"Not A Name!"}},
		"a person":                    {JobAccounts: []string{"fionnuala"}},
	} {
		_, err := svc.UpdatePortalTrust(ctx, req)
		assert.Equal(t, bcode.ErrPortalTrustInvalid, err, name)
	}
	got, err := svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{
		JobIssuers:  []apisv1.JobIssuer{{Issuer: "https://token.actions.githubusercontent.com", Audience: "velaux"}},
		JobAccounts: []string{"deployer"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"deployer"}, got.JobAccounts)
	assert.Equal(t, "velaux", got.JobIssuers[0].Audience)
}

// An account pinned before the portal has called as it is made then, as the
// portal's first call would make it, so the first job call works.
func TestPinningAJobAccountTheHubHasNotSeenMakesIt(t *testing.T) {
	ctx := context.Background()
	svc := trustSvc(t, apisv1.PortalTrust{})
	got, err := svc.UpdatePortalTrust(ctx, apisv1.PortalTrust{
		JobIssuers:  []apisv1.JobIssuer{{Issuer: "https://token.actions.githubusercontent.com", Audience: "velaux"}},
		JobAccounts: []string{"builder"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"builder"}, got.JobAccounts)
	made := &model.User{Name: "builder"}
	require.NoError(t, svc.Store.Get(ctx, made))
	assert.True(t, made.Service, "a service account")
	assert.True(t, made.FromPortal, "the portal's account of that name")
	assert.Empty(t, made.UserRoles, "with no roles until an admin gives it some")
}
