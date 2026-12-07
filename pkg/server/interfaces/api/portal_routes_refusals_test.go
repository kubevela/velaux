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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// gapCalls records each service call a handler made, as "method arg...".
type gapCalls struct {
	calls []string
	err   error
}

func (g *gapCalls) add(call ...string) error {
	g.calls = append(g.calls, strings.Join(call, " "))
	return g.err
}

// gapKeys is a service key service that records its calls.
type gapKeys struct {
	service.ServiceKeyService
	gapCalls
}

func (k *gapKeys) ListServiceKeys(context.Context) (*apis.ListServiceKeysResponse, error) {
	return &apis.ListServiceKeysResponse{}, k.add("list")
}

func (k *gapKeys) CreateServiceKey(_ context.Context, creator string, req apis.CreateServiceKeyRequest) (*apis.CreateServiceKeyResponse, error) {
	return &apis.CreateServiceKeyResponse{}, k.add("create", creator, req.Name)
}

func (k *gapKeys) DeleteServiceKey(_ context.Context, id string) error {
	return k.add("delete", id)
}

func (k *gapKeys) GetServiceKey(_ context.Context, id string) (*apis.ServiceKeyBase, error) {
	return &apis.ServiceKeyBase{}, k.add("get", id)
}

func (k *gapKeys) RotateServiceKey(_ context.Context, id string) (*apis.CreateServiceKeyResponse, error) {
	return &apis.CreateServiceKeyResponse{}, k.add("rotate", id)
}

// gapTrust is a portal trust service that records its calls.
type gapTrust struct {
	service.PortalTrustService
	gapCalls
}

func (p *gapTrust) GetPortalTrust(context.Context) (*apis.PortalTrust, error) {
	return &apis.PortalTrust{}, p.add("get")
}

func (p *gapTrust) UpdatePortalTrust(_ context.Context, t apis.PortalTrust) (*apis.PortalTrust, error) {
	return &t, p.add("update")
}

// gapHubs is a hub service that records its calls.
type gapHubs struct {
	service.HubService
	gapCalls
	closedErr error
}

func (h *gapHubs) ListHubs(context.Context) (*apis.ListHubsResponse, error) {
	return &apis.ListHubsResponse{Hubs: []apis.HubBase{{Name: "eu"}}}, h.add("list")
}

func (h *gapHubs) MarkClosed(_ context.Context, user string, hubs []apis.HubBase) error {
	h.calls = append(h.calls, "markClosed "+user)
	return h.closedErr
}

func (h *gapHubs) GetHub(_ context.Context, name string) (*apis.HubBase, error) {
	return &apis.HubBase{}, h.add("get", name)
}

func (h *gapHubs) CreateHub(_ context.Context, req apis.CreateHubRequest) (*apis.HubBase, error) {
	return &apis.HubBase{}, h.add("create", req.Name)
}

func (h *gapHubs) UpdateHub(_ context.Context, name string, _ apis.UpdateHubRequest) (*apis.HubBase, error) {
	return &apis.HubBase{}, h.add("update", name)
}

func (h *gapHubs) DeleteHub(_ context.Context, name string) error {
	return h.add("delete", name)
}

func (h *gapHubs) CreateJoinToken(_ context.Context, creator string) (*apis.CreateJoinTokenResponse, error) {
	return &apis.CreateJoinTokenResponse{}, h.add("joinToken", creator)
}

func (h *gapHubs) JoinHub(_ context.Context, req apis.JoinHubRequest) (*apis.PortalTrust, error) {
	return &apis.PortalTrust{}, h.add("join", req.Name)
}

func (h *gapHubs) TrustForHubs(context.Context) (*apis.PortalTrust, error) {
	return &apis.PortalTrust{}, h.add("trust")
}

func (h *gapHubs) GetHubSettings(context.Context) (*apis.HubSettings, error) {
	return &apis.HubSettings{}, h.add("settings")
}

func (h *gapHubs) UpdateHubSettings(_ context.Context, s apis.HubSettings) (*apis.HubSettings, error) {
	return &s, h.add("updateSettings", s.GroupBy)
}

func (h *gapHubs) UpdateReleasePath(_ context.Context, steps []apis.ReleaseStep) (*apis.HubSettings, error) {
	return &apis.HubSettings{}, h.add("releasePath")
}

// gapIntegrations is a token integration and machine access service that records its calls.
type gapIntegrations struct {
	service.TokenIntegrationService
	service.MachineAccessService
	gapCalls
}

func (g *gapIntegrations) ListTokenIntegrations(context.Context) (*apis.ListTokenIntegrationsResponse, error) {
	return &apis.ListTokenIntegrationsResponse{}, g.add("list")
}

func (g *gapIntegrations) GetTokenIntegration(_ context.Context, name string) (*apis.TokenIntegration, error) {
	return &apis.TokenIntegration{}, g.add("get", name)
}

func (g *gapIntegrations) CreateTokenIntegration(_ context.Context, in apis.TokenIntegration) (*apis.TokenIntegration, error) {
	return &in, g.add("create", in.Name)
}

func (g *gapIntegrations) UpdateTokenIntegration(_ context.Context, name string, in apis.TokenIntegration) (*apis.TokenIntegration, error) {
	return &in, g.add("update", name)
}

func (g *gapIntegrations) DeleteTokenIntegration(_ context.Context, name string) error {
	return g.add("delete", name)
}

func (g *gapIntegrations) TestToken(_ context.Context, token string) (*apis.TokenTestResult, error) {
	return &apis.TokenTestResult{}, g.add("test", token)
}

func (g *gapIntegrations) GetMachineAccess(context.Context) (*apis.MachineAccess, error) {
	return &apis.MachineAccess{}, g.add("getAccess")
}

func (g *gapIntegrations) UpdateMachineAccess(_ context.Context, m apis.MachineAccess) (*apis.MachineAccess, error) {
	return &m, g.add("updateAccess")
}

// gapCall runs handler on a request for method target with body, signed in as
// user (none when empty), made with service key key (none when empty).
func gapCall(handler restful.RouteFunction, method, target, body, user, key string, params map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", restful.MIME_JSON)
	ctx := r.Context()
	if user != "" {
		ctx = context.WithValue(ctx, &apis.CtxKeyUser, user)
		ctx = utils.WithUsername(ctx, user)
	}
	if key != "" {
		ctx = context.WithValue(ctx, &apis.CtxKeyServiceKey, key)
	}
	req := restful.NewRequest(r.WithContext(ctx))
	for k, v := range params {
		req.PathParameters()[k] = v
	}
	rec := httptest.NewRecorder()
	res := restful.NewResponse(rec)
	res.SetRequestAccepts(restful.MIME_JSON)
	handler(req, res)
	return rec
}

// gapRefused is whether rec refuses a request as a bad one: a body that is not
// JSON, or one that fails validation.
func gapRefused(t *testing.T, rec *httptest.ResponseRecorder, body string) {
	t.Helper()
	assert.Equal(t, http.StatusBadRequest, rec.Code, body)
}

func TestOnlyACallMadeWithAServiceKeyReadsOrRotatesItsOwnKey(t *testing.T) {
	keys, trust := &gapKeys{}, &gapTrust{}
	s := &serviceKey{ServiceKeyService: keys, PortalTrustService: trust}

	for name, h := range map[string]restful.RouteFunction{"self": s.self, "trust": s.trust, "rotate": s.rotate} {
		rec := gapCall(h, http.MethodGet, "/api/v1/service_keys/self", "", "admin", "", nil)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s, signed in as a person", name)
		assert.Contains(t, rec.Body.String(), "26001", name)
	}
	assert.Empty(t, keys.calls, "no key is read or rotated for a person's session")
	assert.Empty(t, trust.calls)

	gapCall(s.self, http.MethodGet, "/api/v1/service_keys/self", "", "admin", "k1", nil)
	gapCall(s.rotate, http.MethodPost, "/api/v1/service_keys/self/rotate", "", "admin", "k1", nil)
	rec := gapCall(s.trust, http.MethodGet, "/api/v1/service_keys/self/trust", "", "admin", "k1", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []string{"get k1", "rotate k1"}, keys.calls, "the key the call was made with, never one it names")
	assert.Equal(t, []string{"get"}, trust.calls)
}

func TestAServiceKeyRefusalIsAnsweredAsItsOwnError(t *testing.T) {
	keys, trust := &gapKeys{gapCalls: gapCalls{err: bcode.ErrServiceKeyInvalid}}, &gapTrust{gapCalls: gapCalls{err: bcode.ErrServiceKeyInvalid}}
	s := &serviceKey{ServiceKeyService: keys, PortalTrustService: trust}
	for name, h := range map[string]restful.RouteFunction{"self": s.self, "trust": s.trust, "rotate": s.rotate, "list": s.list, "delete": s.delete} {
		rec := gapCall(h, http.MethodGet, "/api/v1/service_keys/self", "", "admin", "k1", map[string]string{"serviceKeyID": "k2"})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, name)
	}
	rec := gapCall(s.create, http.MethodPost, "/api/v1/service_keys", `{"name":"ci","scope":"hub"}`, "admin", "", nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAServiceKeyIsCreatedByWhoeverIsSignedIn(t *testing.T) {
	keys := &gapKeys{}
	s := &serviceKey{ServiceKeyService: keys}

	rec := gapCall(s.create, http.MethodPost, "/api/v1/service_keys", `{"name":"ci","scope":"hub","creator":"someone-else"}`, "admin", "", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	gapCall(s.delete, http.MethodDelete, "/api/v1/service_keys/k9", "", "admin", "", map[string]string{"serviceKeyID": "k9"})
	gapCall(s.list, http.MethodGet, "/api/v1/service_keys", "", "admin", "", nil)
	assert.Equal(t, []string{"create admin ci", "delete k9", "list"}, keys.calls)
}

func TestAMalformedServiceKeyRequestIsRefusedBeforeTheService(t *testing.T) {
	keys := &gapKeys{}
	s := &serviceKey{ServiceKeyService: keys}
	for _, body := range []string{`{"name":`, `{"name":"Not A Name","scope":"hub"}`, `{"name":"","scope":"hub"}`} {
		gapRefused(t, gapCall(s.create, http.MethodPost, "/api/v1/service_keys", body, "admin", "", nil), body)
	}
	assert.Empty(t, keys.calls)
}

func TestPortalTrustIsSetFromAWellFormedBodyOnly(t *testing.T) {
	trust := &gapTrust{}
	p := &portalTrustAPI{PortalTrustService: trust}
	gapRefused(t, gapCall(p.update, http.MethodPut, "/api/v1/portal_trust", `{"issuer":`, "admin", "", nil), `{"issuer":`)
	assert.Empty(t, trust.calls)

	gapCall(p.update, http.MethodPut, "/api/v1/portal_trust", `{}`, "admin", "", nil)
	gapCall(p.get, http.MethodGet, "/api/v1/portal_trust", "", "admin", "", nil)
	assert.Equal(t, []string{"update", "get"}, trust.calls)

	trust.err = bcode.ErrIdentityInvalid
	rec := gapCall(p.update, http.MethodPut, "/api/v1/portal_trust", `{}`, "admin", "", nil)
	assert.Equal(t, bcode.ErrIdentityInvalid.HTTPCode, int32(rec.Code))
}

func TestTheHubListMarksTheHubsClosedToTheSignedInUser(t *testing.T) {
	hubs := &gapHubs{}
	h := &hub{HubService: hubs}

	rec := gapCall(h.list, http.MethodGet, "/api/v1/hubs", "", "fionnuala", "", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []string{"list", "markClosed fionnuala"}, hubs.calls)

	hubs.calls, hubs.closedErr = nil, errors.New("the store is down")
	rec = gapCall(h.list, http.MethodGet, "/api/v1/hubs", "", "fionnuala", "", nil)
	assert.Equal(t, http.StatusInternalServerError, rec.Code, "a list that cannot say which hubs are shut is not sent")
	assert.NotContains(t, rec.Body.String(), `"eu"`)

	hubs.calls, hubs.err = nil, bcode.ErrHubNotFound
	rec = gapCall(h.list, http.MethodGet, "/api/v1/hubs", "", "fionnuala", "", nil)
	assert.Equal(t, bcode.ErrHubNotFound.HTTPCode, int32(rec.Code))
	assert.Equal(t, []string{"list"}, hubs.calls, "nothing to mark")
}

func TestAMalformedHubRequestIsRefusedBeforeTheService(t *testing.T) {
	hubs := &gapHubs{}
	h := &hub{HubService: hubs}
	join := &hubJoin{HubService: hubs}
	settings := &hubSettings{HubService: hubs}

	for _, c := range []struct {
		handler restful.RouteFunction
		body    string
	}{
		{h.create, `{"name":`},
		{h.create, `{"name":"Not A Name","url":"https://eu","key":"k"}`},
		{h.update, `{"alias":`},
		{h.update, `{"alias":"` + strings.Repeat("a", 200) + `"}`},
		{join.join, `{"token":`},
		{join.join, `{"token":"t","name":"Not A Name","url":"https://eu","key":"k"}`},
		{settings.update, `{"groupBy":`},
		{settings.releasePath, `{"steps":`},
	} {
		gapRefused(t, gapCall(c.handler, http.MethodPost, "/api/v1/hubs", c.body, "admin", "", map[string]string{"hubName": "eu"}), c.body)
	}
	assert.Empty(t, hubs.calls)
}

func TestAHubJoinIsRefusedAsTheServiceRefusesIt(t *testing.T) {
	hubs := &gapHubs{gapCalls: gapCalls{err: bcode.ErrJoinTokenInvalid}}
	join := &hubJoin{HubService: hubs}
	rec := gapCall(join.join, http.MethodPost, "/api/v1/hub_join", `{"token":"used","name":"eu","url":"https://eu","key":"k"}`, "", "", nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "27008")
	assert.Equal(t, []string{"join eu"}, hubs.calls)
}

func TestHubRoutesActOnTheHubInThePath(t *testing.T) {
	hubs := &gapHubs{}
	h := &hub{HubService: hubs}
	settings := &hubSettings{HubService: hubs}
	eu := map[string]string{"hubName": "eu"}

	gapCall(h.detail, http.MethodGet, "/api/v1/hubs/eu", "", "admin", "", eu)
	gapCall(h.create, http.MethodPost, "/api/v1/hubs", `{"name":"us","url":"https://us","key":"k"}`, "admin", "", nil)
	gapCall(h.update, http.MethodPut, "/api/v1/hubs/eu", `{"url":"https://eu"}`, "admin", "", eu)
	gapCall(h.delete, http.MethodDelete, "/api/v1/hubs/eu", "", "admin", "", eu)
	gapCall(h.joinToken, http.MethodPost, "/api/v1/hubs/join_tokens", "", "admin", "", nil)
	gapCall(settings.get, http.MethodGet, "/api/v1/hub_settings", "", "admin", "", nil)
	gapCall(settings.update, http.MethodPut, "/api/v1/hub_settings", `{"groupBy":"region"}`, "admin", "", nil)
	gapCall(settings.trust, http.MethodGet, "/api/v1/hub_settings/trust", "", "admin", "", nil)
	gapCall(settings.releasePath, http.MethodPut, "/api/v1/hub_settings/release_path", `{"steps":[]}`, "admin", "", nil)

	assert.Equal(t, []string{"get eu", "create us", "update eu", "delete eu", "joinToken admin", "settings", "updateSettings region", "trust", "releasePath"}, hubs.calls,
		"a join token names who made it from the session")
}

func TestATokenIntegrationIsCheckedBeforeTheService(t *testing.T) {
	svc := &gapIntegrations{}
	ti := &tokenIntegration{TokenIntegrationService: svc, MachineAccessService: svc}
	for _, c := range []struct {
		handler restful.RouteFunction
		body    string
	}{
		{ti.create, `{"name":`},
		{ti.create, `{"name":"Not A Name","type":"github"}`},
		{ti.update, `{"name":"Not A Name","type":"github"}`},
		{ti.testToken, `{"token":`},
		{ti.updateAccess, `{"allowed":`},
	} {
		gapRefused(t, gapCall(c.handler, http.MethodPost, "/api/v1/token_integrations", c.body, "admin", "", map[string]string{"integrationName": "gh"}), c.body)
	}
	assert.Empty(t, svc.calls)
}

func TestTokenIntegrationRoutesActOnTheIntegrationInThePath(t *testing.T) {
	svc := &gapIntegrations{}
	ti := &tokenIntegration{TokenIntegrationService: svc, MachineAccessService: svc}
	gh := map[string]string{"integrationName": "gh"}

	gapCall(ti.list, http.MethodGet, "/api/v1/token_integrations", "", "admin", "", nil)
	gapCall(ti.get, http.MethodGet, "/api/v1/token_integrations/gh", "", "admin", "", gh)
	gapCall(ti.create, http.MethodPost, "/api/v1/token_integrations", `{"name":"gh","type":"github"}`, "admin", "", nil)
	gapCall(ti.update, http.MethodPut, "/api/v1/token_integrations/gh", `{"name":"other","type":"github"}`, "admin", "", gh)
	gapCall(ti.delete, http.MethodDelete, "/api/v1/token_integrations/gh", "", "admin", "", gh)
	gapCall(ti.testToken, http.MethodPost, "/api/v1/token_integrations/test_token", `{"token":"ey.x.y"}`, "admin", "", nil)
	gapCall(ti.getAccess, http.MethodGet, "/api/v1/token_integrations/machine_access", "", "admin", "", nil)
	gapCall(ti.updateAccess, http.MethodPut, "/api/v1/token_integrations/machine_access", `{}`, "admin", "", nil)

	assert.Equal(t, []string{"list", "get gh", "create gh", "update gh", "delete gh", "test ey.x.y", "getAccess", "updateAccess"}, svc.calls,
		"an update names the integration by its path, not its body")

	svc.calls, svc.err = nil, bcode.ErrServiceKeyAction
	rec := gapCall(ti.delete, http.MethodDelete, "/api/v1/token_integrations/gh", "", "admin", "", gh)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}
