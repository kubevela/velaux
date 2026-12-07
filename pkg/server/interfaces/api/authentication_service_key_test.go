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

package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
	"github.com/kubevela/velaux/pkg/server/utils/ratelimit"
)

const portalKey = "vsk_0123456789abcdef_secret"

type keys struct{ service.ServiceKeyService }

// lastFrom is the caller address the last key check was given.
var lastFrom string

// hubsKey is a personal key that manages hubs, made by fionnuala.
const hubsKey = "vsk_fedcba9876543210_secret"

// appsKey is a personal key that reads applications on hubs labelled env=prod, made by fionnuala.
const appsKey = "vsk_2222222222222222_secret"

// joinKey is a personal key that may only mint join tokens, for hubs labelled env=ci.

// mixedKey is a personal key that reads applications and hubs.
const mixedKey = "vsk_3333333333333333_secret"
const joinKey = "vsk_1111111111111111_secret"

// botKey is a service key that reads applications as the service account ci-bot, made by fionnuala.
const botKey = "vsk_4444444444444444_secret"

// rulesKey is a personal key that reads applications and may list clusters by a rule of its own, made by fionnuala.
const rulesKey = "vsk_5555555555555555_secret"

// listClusters is rulesKey's own rule.
var listClusters = []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}

func (keys) VerifyServiceKey(_ context.Context, token, from string) (*model.ServiceKey, error) {
	lastFrom = from
	if token == portalKey {
		return &model.ServiceKey{ID: "0123456789abcdef", Scope: model.ServiceKeyScopePortal}, nil
	}
	if token == hubsKey {
		return &model.ServiceKey{ID: "fedcba9876543210", Scope: model.ServiceKeyScopePersonal, Creator: "fionnuala", Permissions: []string{"hubs-join", "hubs-read", "hubs-write", "hubs-delete"}}, nil
	}
	if token == appsKey {
		return &model.ServiceKey{ID: "2222222222222222", Scope: model.ServiceKeyScopePersonal, Creator: "fionnuala", Permissions: []string{"applications-read"}, HubLabels: []string{"env=prod"}}, nil
	}
	if token == rulesKey {
		return &model.ServiceKey{ID: "5555555555555555", Scope: model.ServiceKeyScopePersonal, Creator: "fionnuala", Permissions: []string{"applications-read"}, Rules: listClusters}, nil
	}
	if token == mixedKey {
		return &model.ServiceKey{ID: "3333333333333333", Scope: model.ServiceKeyScopePersonal, Creator: "fionnuala", Permissions: []string{"applications-read", "hubs-read"}}, nil
	}
	if token == botKey {
		return &model.ServiceKey{ID: "4444444444444444", Scope: model.ServiceKeyScopeService, Creator: "fionnuala", Account: "ci-bot", Permissions: []string{"applications-read"}}, nil
	}
	if token == joinKey {
		return &model.ServiceKey{ID: "1111111111111111", Scope: model.ServiceKeyScopePersonal, Creator: "fionnuala", Permissions: []string{"hubs-join"}, HubLabels: []string{"env=ci"}}, nil
	}
	return nil, bcode.ErrServiceKeyInvalid
}

func businessCode(t *testing.T, rec *httptest.ResponseRecorder) int32 {
	t.Helper()
	var b bcode.Bcode
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &b))
	return b.BusinessCode
}

func TestServiceKeyActsAsTheNamedUser(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{names: true})
	defer UseServiceKeys(nil, nil, nil)

	t.Run("a portal key acts as the user it names", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		req.Header.Set(ActAsHeader, "fionnuala")
		require.True(t, authTokenCheck(req, httptest.NewRecorder()))
		assert.Equal(t, "fionnuala", req.Context().Value(&apis.CtxKeyUser))
		assert.Equal(t, "0123456789abcdef", req.Context().Value(&apis.CtxKeyServiceKey))
		assert.Equal(t, "192.0.2.1", lastFrom, "the caller's address, without its port")
	})

	t.Run("a key that names nobody is refused", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		rec := httptest.NewRecorder()
		assert.False(t, authTokenCheck(req, rec))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, bcode.ErrActAsRequired.BusinessCode, businessCode(t, rec))
	})

	t.Run("a wrong key is refused", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer vsk_0123456789abcdef_wrong")
		req.Header.Set(ActAsHeader, "fionnuala")
		rec := httptest.NewRecorder()
		assert.False(t, authTokenCheck(req, rec))
		assert.Equal(t, bcode.ErrServiceKeyInvalid.BusinessCode, businessCode(t, rec))
	})

	t.Run("a login token ignores the header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+accessToken(t, "fiachra", time.Now().Add(time.Hour)))
		req.Header.Set(ActAsHeader, "admin")
		require.True(t, authTokenCheck(req, httptest.NewRecorder()))
		assert.Equal(t, "fiachra", req.Context().Value(&apis.CtxKeyUser))
		assert.Nil(t, req.Context().Value(&apis.CtxKeyServiceKey))
	})

	t.Run("a key is refused when no keys are wired", func(t *testing.T) {
		UseServiceKeys(nil, nil, nil)
		defer UseServiceKeys(keys{}, &users{}, trust{names: true})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		req.Header.Set(ActAsHeader, "fionnuala")
		assert.False(t, authTokenCheck(req, httptest.NewRecorder()))
	})
}

type users struct {
	service.UserService
	known   map[string]*model.User
	created []string
}

func (u *users) GetOrCreateActingUser(_ context.Context, name string) (*model.User, error) {
	if user, ok := u.known[name]; ok {
		return user, nil
	}
	u.created = append(u.created, name)
	return &model.User{Name: name}, nil
}

func TestActingUserIsCreatedWithNoRoles(t *testing.T) {
	us := &users{known: map[string]*model.User{"off": {Name: "off", Disabled: true}}}
	UseServiceKeys(keys{}, us, trust{names: true})
	defer UseServiceKeys(nil, nil, nil)
	actAs := func(name string) (*httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		req.Header.Set(ActAsHeader, name)
		rec := httptest.NewRecorder()
		return rec, authTokenCheck(req, rec)
	}

	_, ok := actAs("fiachra")
	assert.True(t, ok, "a user a portal names for the first time carries on")
	assert.Equal(t, []string{"fiachra"}, us.created, "and exists before any permission check reads it")

	rec, ok := actAs("off")
	assert.False(t, ok, "a disabled user is refused through a key")
	assert.Equal(t, bcode.ErrUserDisabled.BusinessCode, businessCode(t, rec))
}

func TestServiceKeyAloneReadsSystemInfo(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{names: true})
	defer UseServiceKeys(nil, nil, nil)
	call := func(method, path string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}

	for _, c := range [][2]string{
		{http.MethodGet, "/api/v1/service_keys/self"},
		{http.MethodPost, "/api/v1/service_keys/self/rotate"},
		{http.MethodGet, "/api/v1/service_keys/self/trust"},
	} {
		req, _, ok := call(c[0], c[1])
		assert.True(t, ok, "a key reads and rotates itself, and reads what the hub trusts its portal with (%s %s), with no user", c[0], c[1])
		assert.Nil(t, req.Context().Value(&apis.CtxKeyUser))
	}

	for _, path := range []string{"/api/v1/system_info", "/api/v1/system_info/"} {
		req, _, ok := call(http.MethodGet, path)
		assert.True(t, ok, "a portal's health check reads %s with no user", path)
		assert.Nil(t, req.Context().Value(&apis.CtxKeyUser), "and acts as nobody")
		assert.Equal(t, "0123456789abcdef", req.Context().Value(&apis.CtxKeyServiceKey))
	}

	for _, c := range [][2]string{
		{http.MethodPut, "/api/v1/system_info"},
		{http.MethodGet, "/api/v1/system_info/../users"},
		{http.MethodGet, "/api/v1/applications"},
		{http.MethodGet, "/api/v1/service_keys"},
		{http.MethodDelete, "/api/v1/service_keys/self"},
		{http.MethodPut, "/api/v1/service_keys/self/trust"},
		{http.MethodPut, "/api/v1/portal_trust"},
	} {
		_, rec, ok := call(c[0], c[1])
		assert.False(t, ok, "%s %s still needs a user", c[0], c[1])
		assert.Equal(t, bcode.ErrActAsRequired.BusinessCode, businessCode(t, rec))
	}
}

func TestCallerAddressThroughTrustedProxies(t *testing.T) {
	require.NoError(t, TrustProxies([]string{"10.0.0.0/8"}))
	defer func() { require.NoError(t, TrustProxies(nil)) }()
	for name, c := range map[string]struct{ remote, forwarded, want string }{
		"direct":                         {"203.0.113.5:4100", "", "203.0.113.5"},
		"an untrusted caller's header":   {"203.0.113.5:4100", "10.1.1.1", "203.0.113.5"},
		"through a trusted proxy":        {"10.0.0.2:4100", "198.51.100.7", "198.51.100.7"},
		"through two trusted proxies":    {"10.0.0.2:4100", "198.51.100.7, 10.0.0.9", "198.51.100.7"},
		"a forged hop before the client": {"10.0.0.2:4100", "1.2.3.4, 198.51.100.7", "198.51.100.7"},
		"only trusted hops":              {"10.0.0.2:4100", "10.0.0.3", "10.0.0.3"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = c.remote
		if c.forwarded != "" {
			req.Header.Set("X-Forwarded-For", c.forwarded)
		}
		assert.Equal(t, c.want, callerAddress(req), name)
	}
	assert.Error(t, TrustProxies([]string{"not a network"}))
}

// trust identifies "good" as fionnuala and "admin" as a hub admin held to project roles.
type trust struct {
	service.PortalTrustService
	names bool
}

func (t trust) AllowsNames(context.Context) bool { return t.names }

func (trust) Identify(_ context.Context, token, keyID string) (*model.User, string, error) {
	switch {
	case keyID != "0123456789abcdef":
		return nil, "", bcode.ErrIdentityInvalid
	case token == "good":
		return &model.User{Name: "fionnuala-example-com", Email: "fionnuala@example.com"}, "", nil
	case token == "admin":
		return &model.User{Name: "admin", UserRoles: []string{"admin"}}, service.PortalCeilingProject, nil
	}
	return nil, "", bcode.ErrIdentityInvalid
}

// TakeGroups takes "groups:<group>" as the user's groups.
func (trust) TakeGroups(_ context.Context, user *model.User, token, keyID string) error {
	if group, ok := strings.CutPrefix(token, "groups:"); ok && keyID == "0123456789abcdef" {
		user.Groups = []string{group}
		return nil
	}
	return bcode.ErrIdentityInvalid
}

// KeyLimit takes "limit:<sets>" made for the portal's key.
func (trust) KeyLimit(_ context.Context, token, keyID string) ([]string, []model.PermissionRule, error) {
	if sets, ok := strings.CutPrefix(token, "limit:"); ok && keyID == "0123456789abcdef" {
		return strings.Split(sets, ","), nil, nil
	}
	return nil, nil, bcode.ErrIdentityInvalid
}

// A portal's call for a key or CI token is held on the hub to the sets the
// portal signed for it; a call without one is the user's alone.
func TestAPortalsCallIsHeldToTheSetsItSigned(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(headers map[string]string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}
	req, _, ok := call(map[string]string{IdentityHeader: "good", service.KeyLimitHeader: "limit:applications-read,app-support"})
	require.True(t, ok)
	assert.Equal(t, "fionnuala-example-com", req.Context().Value(&apis.CtxKeyUser))
	assert.Equal(t, []string{"applications-read", "app-support"}, service.KeyLimitFrom(req.Context()).Sets)

	req, _, ok = call(map[string]string{IdentityHeader: "good"})
	require.True(t, ok)
	assert.Nil(t, service.KeyLimitFrom(req.Context()), "a person signed in on the portal is held to nothing more")

	_, rec, ok := call(map[string]string{IdentityHeader: "good", service.KeyLimitHeader: "forged"})
	assert.False(t, ok, "a limit the portal did not sign refuses the call, never drops the limit")
	assert.Equal(t, bcode.ErrIdentityInvalid.BusinessCode, businessCode(t, rec))
}

func TestServiceKeyCarriesTheUsersIdentity(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(headers map[string]string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}

	req, _, ok := call(map[string]string{IdentityHeader: "good"})
	require.True(t, ok)
	assert.Equal(t, "fionnuala-example-com", req.Context().Value(&apis.CtxKeyUser), "the user the token proves")
	assert.Equal(t, "", service.PortalCeilingFrom(req.Context()), "their roles taken whole")

	req, _, ok = call(map[string]string{IdentityHeader: "good", JobHeader: "job-token"})
	require.True(t, ok)
	assert.Equal(t, "job-token", service.JobTokenFrom(req.Context()), "a portal's call carries the job token for the hub to check")

	req, _, ok = call(map[string]string{IdentityHeader: "good", ActAsHeader: "admin"})
	require.True(t, ok)
	assert.Equal(t, "fionnuala-example-com", req.Context().Value(&apis.CtxKeyUser), "a name alongside a token is ignored")

	_, rec, ok := call(map[string]string{ActAsHeader: "fionnuala"})
	assert.False(t, ok, "a bare name, where the hub does not allow names")
	assert.Equal(t, bcode.ErrIdentityRequired.BusinessCode, businessCode(t, rec))

	_, rec, ok = call(map[string]string{IdentityHeader: "forged"})
	assert.False(t, ok)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	req, _, ok = call(map[string]string{IdentityHeader: "admin"})
	require.True(t, ok, "a hub admin is let in, held to less")
	assert.Equal(t, "admin", req.Context().Value(&apis.CtxKeyUser))
	assert.Equal(t, service.PortalCeilingProject, service.PortalCeilingFrom(req.Context()))
}

func TestPersonalKeyThatReadsApplicationsOnAHub(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(method, path string, headers map[string]string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+appsKey)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}
	for _, path := range []string{"/api/v1/applications", "/api/v1/applications/", "/api/v1/applications/shop/status", "/api/v1/applications/shop/records"} {
		req, _, ok := call(http.MethodGet, path, nil)
		require.True(t, ok, path)
		assert.Equal(t, "fionnuala", req.Context().Value(&apis.CtxKeyUser), "reads as whoever made it, so their roles decide what it sees")
	}
	// What it may do is for each permission check to say, held to its sets.
	for _, c := range [][2]string{
		{http.MethodPost, "/api/v1/applications"},
		{http.MethodDelete, "/api/v1/applications/shop"},
		{http.MethodGet, "/api/v1/users"},
	} {
		req, _, ok := call(c[0], c[1], nil)
		require.True(t, ok, "%s %s", c[0], c[1])
		assert.Equal(t, []string{"applications-read"}, service.KeyLimitFrom(req.Context()).Sets, "%s %s", c[0], c[1])
	}
	req, _, ok := call(http.MethodGet, "/api/v1/applications", map[string]string{ActAsHeader: "admin", IdentityHeader: "good"})
	require.True(t, ok)
	assert.Equal(t, "fionnuala", req.Context().Value(&apis.CtxKeyUser), "it never acts as anyone else")
}

func TestPersonalKeyReadsEveryHubsApplicationsOnAPortal(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(method, path string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+appsKey)
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}
	for _, path := range []string{"/api/v1/all/applications", "/hubs/eu/api/v1/applications", "/hubs/eu/api/v1/applications/shop/status"} {
		req, _, ok := call(http.MethodGet, path)
		require.True(t, ok, path)
		assert.Equal(t, "fionnuala", req.Context().Value(&apis.CtxKeyUser), "each hub is read as whoever made it")
		assert.Equal(t, []string{"env=prod"}, service.HubLabelsOf(req.Context()), "only the hubs its labels name")
	}
	// The hubs hold whatever else it calls to its sets.
	req, _, ok := call(http.MethodDelete, "/hubs/eu/api/v1/applications/shop")
	require.True(t, ok)
	assert.Equal(t, []string{"applications-read"}, service.KeyLimitFrom(req.Context()).Sets)
}

func TestPersonalKeyDoesOnlyWhatItNames(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(method, path string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+joinKey)
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}
	req, _, ok := call(http.MethodPost, "/api/v1/hubs/join_tokens")
	require.True(t, ok, "a join key mints join tokens")
	assert.Equal(t, []string{"env=ci"}, service.HubLabelsOf(req.Context()), "limited to the hubs its labels name")
	assert.Equal(t, []string{"hubs-join"}, service.KeyLimitFrom(req.Context()).Sets, "the hub checks hold it to its sets")
}

func TestAKeysOwnRulesHoldItBesideItsSets(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/clusters", nil)
	req.Header.Set("Authorization", "Bearer "+rulesKey)
	require.True(t, authTokenCheck(req, httptest.NewRecorder()))
	limit := service.KeyLimitFrom(req.Context())
	assert.Equal(t, []string{"applications-read"}, limit.Sets)
	assert.Equal(t, listClusters, limit.Rules)
}

func TestPersonalKeyMayHoldSeveralPermissionSets(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/all/applications", nil)
	req.Header.Set("Authorization", "Bearer "+mixedKey)
	require.True(t, authTokenCheck(req, httptest.NewRecorder()))
	assert.Equal(t, []string{"applications-read", "hubs-read"}, service.KeyLimitFrom(req.Context()).Sets)
}

func TestPersonalKeyManagesHubsAsItsCreator(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(method, path string, headers map[string]string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+hubsKey)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}
	for _, c := range [][2]string{
		{http.MethodPost, "/api/v1/hubs"},
		{http.MethodPut, "/api/v1/hubs/eu"},
		{http.MethodPost, "/api/v1/hubs/join_tokens"},
	} {
		req, _, ok := call(c[0], c[1], nil)
		require.True(t, ok, "%s %s", c[0], c[1])
		assert.Equal(t, "fionnuala", req.Context().Value(&apis.CtxKeyUser), "acts as whoever made it, so their roles still decide")
	}
	req, _, ok := call(http.MethodGet, "/api/v1/hubs", map[string]string{ActAsHeader: "admin", IdentityHeader: "good"})
	require.True(t, ok)
	assert.Equal(t, "fionnuala", req.Context().Value(&apis.CtxKeyUser), "it never acts as anyone else")
}

func TestServiceKeyActsAsItsAccount(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(method, path string, headers map[string]string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+botKey)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}
	for _, path := range []string{"/api/v1/applications", "/api/v1/all/applications", "/hubs/eu/api/v1/applications/shop"} {
		req, _, ok := call(http.MethodGet, path, map[string]string{ActAsHeader: "admin", IdentityHeader: "good"})
		require.True(t, ok, path)
		assert.Equal(t, "ci-bot", req.Context().Value(&apis.CtxKeyUser), "acts as its account, never its maker or a named user")
		assert.Equal(t, "4444444444444444", req.Context().Value(&apis.CtxKeyServiceKey))
	}
	req, _, ok := call(http.MethodDelete, "/api/v1/applications/shop", nil)
	require.True(t, ok)
	assert.Equal(t, []string{"applications-read"}, service.KeyLimitFrom(req.Context()).Sets, "held to its sets by the permission check")
}

type integrations struct {
	service.TokenIntegrationService
}

// providerToken is an unsigned JWT naming iss and sub; the fake integrations
// trust it by subject alone.
func providerToken(iss, sub string) string {
	enc := func(v map[string]string) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]string{"alg": "RS256"}) + "." + enc(map[string]string{"iss": iss, "sub": sub}) + ".sig"
}

func (integrations) SignIn(_ context.Context, token string) (*service.TokenSignIn, error) {
	switch token {
	case providerToken("https://token.actions.githubusercontent.com", "repo:acme/shop:ref:refs/heads/main"):
		return &service.TokenSignIn{Integration: "github", Rule: "r1", Account: "ci-bot", Permissions: []string{"applications-read"}, HubLabels: []string{"env=prod"}}, nil
	case providerToken("https://token.actions.githubusercontent.com", "repo:flannan/shop:ref:refs/heads/main"):
		return nil, bcode.ErrTokenNoRule
	}
	return nil, bcode.ErrTokenUntrusted
}

func TestAProviderTokenActsAsItsRulesAccountAndNoMore(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	UseTokenIntegrations(integrations{})
	defer UseServiceKeys(nil, nil, nil)
	defer UseTokenIntegrations(nil)
	call := func(method, path, token string, headers map[string]string) (*http.Request, *httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		return req, rec, authTokenCheck(req, rec)
	}
	good := providerToken("https://token.actions.githubusercontent.com", "repo:acme/shop:ref:refs/heads/main")
	req, _, ok := call(http.MethodGet, "/api/v1/all/applications", good, map[string]string{ActAsHeader: "admin", IdentityHeader: "good"})
	require.True(t, ok)
	assert.Equal(t, "ci-bot", req.Context().Value(&apis.CtxKeyUser), "the rule's account, never a named user")
	assert.Nil(t, req.Context().Value(&apis.CtxKeyServiceKey), "it is no key, so the key-only routes are not its")
	assert.Equal(t, []string{"env=prod"}, service.HubLabelsOf(req.Context()))
	assert.Equal(t, good, service.JobTokenFrom(req.Context()), "kept for the hubs to check the job themselves")

	assert.Equal(t, []string{"applications-read"}, service.KeyLimitFrom(req.Context()).Sets)
	_, rec, ok := call(http.MethodGet, "/api/v1/applications", providerToken("https://token.actions.githubusercontent.com", "repo:flannan/shop:ref:refs/heads/main"), nil)
	assert.False(t, ok)
	assert.Equal(t, bcode.ErrTokenNoRule.BusinessCode, businessCode(t, rec))
	_, rec, ok = call(http.MethodGet, "/api/v1/applications", providerToken("https://evil.example.com", "x"), nil)
	assert.False(t, ok)
	assert.Equal(t, bcode.ErrTokenUntrusted.BusinessCode, businessCode(t, rec))

	own := accessToken(t, "fionnuala", time.Now().Add(time.Hour))
	req, _, ok = call(http.MethodGet, "/api/v1/users", own, map[string]string{JobHeader: good})
	require.True(t, ok, "VelaUX's own sign-in tokens take their own path")
	assert.Equal(t, "fionnuala", req.Context().Value(&apis.CtxKeyUser))
	assert.Equal(t, "", service.JobTokenFrom(req.Context()), "a job header from anyone but a portal counts for nothing")
}

func TestCallsAreLimitedPerCaller(t *testing.T) {
	UseRateLimits(ratelimit.New(1, 2), nil, nil)
	defer UseRateLimits(nil, nil, nil)
	call := func(user string) (*httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+accessToken(t, user, time.Now().Add(time.Hour)))
		rec := httptest.NewRecorder()
		return rec, authTokenCheck(req, rec)
	}
	for i := 0; i < 2; i++ {
		_, ok := call("fionnuala")
		assert.True(t, ok, "the burst")
	}
	rec, ok := call("fionnuala")
	assert.False(t, ok)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "1", rec.Header().Get("Retry-After"))
	assert.Equal(t, bcode.ErrRateLimited.BusinessCode, businessCode(t, rec))
	_, ok = call("ciara")
	assert.True(t, ok, "one caller's calls hold up no other")
}

func TestSignInsAreLimitedPerNameAndSource(t *testing.T) {
	UseRateLimits(nil, ratelimit.New(1, 2), ratelimit.New(1, 3))
	defer UseRateLimits(nil, nil, nil)
	try := func(user, from string) bool {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = from + ":5555"
		return signInAllowed(req, httptest.NewRecorder(), user)
	}
	assert.True(t, try("admin", "10.0.0.1"))
	assert.True(t, try("admin", "10.0.0.1"))
	assert.False(t, try("admin", "10.0.0.1"), "guessing one name from one place")
	assert.True(t, try("fionnuala", "10.0.0.1"), "another name from the same place")
	assert.False(t, try("ciara", "10.0.0.1"), "but not unlimited names from one place")
	assert.True(t, try("admin", "10.0.0.2"), "the name from somewhere else is not locked out")
}

func TestARequestCountsOnceHoweverOftenItIsChecked(t *testing.T) {
	UseRateLimits(ratelimit.New(1, 2), nil, nil)
	defer UseRateLimits(nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken(t, "fionnuala", time.Now().Add(time.Hour)))
	for i := 0; i < 3; i++ {
		assert.True(t, authTokenCheck(req, httptest.NewRecorder()), "the same request, checked again")
	}
	again := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	again.Header.Set("Authorization", "Bearer "+accessToken(t, "fionnuala", time.Now().Add(time.Hour)))
	assert.True(t, authTokenCheck(again, httptest.NewRecorder()), "the second request is the second call")
}

func (u *users) GetUser(_ context.Context, name string) (*model.User, error) {
	if user, ok := u.known[name]; ok {
		return user, nil
	}
	return nil, bcode.ErrUsernameNotExist
}

func TestAnAccountMayHaveItsOwnCallLimit(t *testing.T) {
	us := &users{known: map[string]*model.User{
		"fionnuala": {Name: "fionnuala"},
		"ci-bot":    {Name: "ci-bot", Service: true, CallLimit: &model.CallLimit{PerSecond: 1, Burst: 5}},
		"loader":    {Name: "loader", Service: true, CallLimit: &model.CallLimit{PerSecond: 0}},
	}}
	UseRateLimits(ratelimit.New(1, 2), nil, nil)
	UseAccountLimits(us)
	defer UseRateLimits(nil, nil, nil)
	defer UseAccountLimits(nil)
	calls := func(user string, n int) int {
		ok := 0
		for i := 0; i < n; i++ {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
			req.Header.Set("Authorization", "Bearer "+accessToken(t, user, time.Now().Add(time.Hour)))
			if authTokenCheck(req, httptest.NewRecorder()) {
				ok++
			}
		}
		return ok
	}
	assert.Equal(t, 2, calls("fionnuala", 10), "the server's limit")
	assert.Equal(t, 5, calls("ci-bot", 10), "its own")
	assert.Equal(t, 50, calls("loader", 50), "no limit")

	us.known["fionnuala"] = &model.User{Name: "fionnuala", CallLimit: &model.CallLimit{PerSecond: 1, Burst: 20}}
	forgetAccountLimit("fionnuala")
	assert.Greater(t, calls("fionnuala", 10), 5, "a changed limit applies at once on this replica")
}

func TestAnAccountsOwnCallLimitHoldsWithTheServersOff(t *testing.T) {
	us := &users{known: map[string]*model.User{
		"capped-bot": {Name: "capped-bot", Service: true, CallLimit: &model.CallLimit{PerSecond: 1, Burst: 3}},
	}}
	UseRateLimits(nil, nil, nil)
	UseAccountLimits(us)
	defer UseAccountLimits(nil)
	ok := 0
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+accessToken(t, "capped-bot", time.Now().Add(time.Hour)))
		if authTokenCheck(req, httptest.NewRecorder()) {
			ok++
		}
	}
	assert.Equal(t, 3, ok, "an account's own limit replaces the server's, even when the server has none")
}

func TestThePortalsBackgroundReadsHaveTheirOwnShare(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	UseRateLimits(ratelimit.New(1, 2), nil, nil)
	defer UseRateLimits(nil, nil, nil)
	call := func(key string, headers map[string]string) bool {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return authTokenCheck(req, httptest.NewRecorder())
	}
	asFionnuala := map[string]string{IdentityHeader: "good"}
	inBackground := map[string]string{IdentityHeader: "good", service.BackgroundHeader: "true"}

	for i := 0; i < 2; i++ {
		assert.True(t, call(portalKey, asFionnuala), "her burst")
	}
	assert.False(t, call(portalKey, asFionnuala), "her share is spent")
	assert.True(t, call(portalKey, inBackground), "the portal keeping her answers fresh costs her nothing")
	assert.True(t, call(portalKey, inBackground))
	assert.False(t, call(portalKey, inBackground), "and is held to a share of its own")
}

func TestOnlyThePortalsKeyReadsInTheBackground(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	UseRateLimits(ratelimit.New(1, 2), nil, nil)
	defer UseRateLimits(nil, nil, nil)
	call := func() bool {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+appsKey)
		req.Header.Set(service.BackgroundHeader, "true")
		return authTokenCheck(req, httptest.NewRecorder())
	}
	assert.True(t, call())
	assert.True(t, call())
	assert.False(t, call(), "a personal key saying it reads in the background is still its maker's call")
}

// The SCIM groups a portal signs beside an identity are taken by the hub,
// and a call with groups the portal did not sign is refused.
func TestAPortalsCallCarriesTheUsersSCIMGroups(t *testing.T) {
	took := &users{}
	UseServiceKeys(keys{}, took, trust{})
	defer UseServiceKeys(nil, nil, nil)
	call := func(headers map[string]string) (*httptest.ResponseRecorder, bool) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		return rec, authTokenCheck(req, rec)
	}
	_, ok := call(map[string]string{IdentityHeader: "good", service.GroupsHeader: "groups:writers"})
	assert.True(t, ok)
	_, ok = call(map[string]string{IdentityHeader: "good"})
	assert.True(t, ok, "no groups said, none taken")
	rec, ok := call(map[string]string{IdentityHeader: "good", service.GroupsHeader: "forged"})
	assert.False(t, ok, "groups the portal did not sign refuse the call")
	assert.Equal(t, bcode.ErrIdentityInvalid.BusinessCode, businessCode(t, rec))
}
