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
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const hubKey = "vsk_0123456789abcdef_hub"

// seen is what a fake hub was sent.
type seen struct {
	path, query, auth, actAs, identity, cookie, job, background, limit, groups string
}

// identity proves each user as "id:<user>:<key id>".
type identity struct{ service.PortalIdentityService }

func (identity) IdentityFor(_ context.Context, user, keyID string) (string, error) {
	return "id:" + user + ":" + keyID, nil
}

// LimitFor proves each limit as "limit:<sets>:<key id>", and a key's own
// rules as "+<n> rules" after the sets.
func (identity) LimitFor(_ context.Context, sets []string, rules []model.PermissionRule, keyID string) (string, error) {
	own := ""
	if len(rules) > 0 {
		own = fmt.Sprintf("+%d rules", len(rules))
	}
	return "limit:" + strings.Join(sets, ",") + own + ":" + keyID, nil
}

// GroupsFor proves each user's groups as "groups:<user>:<key id>".
func (identity) GroupsFor(_ context.Context, user, keyID string) (string, error) {
	return "groups:" + user + ":" + keyID, nil
}

func fakeHub(t *testing.T, tls bool) (*httptest.Server, *[]seen) {
	t.Helper()
	var got []seen
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, seen{r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get(ActAsHeader), r.Header.Get(IdentityHeader), r.Header.Get("Cookie"), r.Header.Get(JobHeader), r.Header.Get(service.BackgroundHeader), r.Header.Get(service.KeyLimitHeader), r.Header.Get(service.GroupsHeader)})
		http.SetCookie(w, &http.Cookie{Name: "hub", Value: "session"})
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	var s *httptest.Server
	if tls {
		s = httptest.NewTLSServer(h)
	} else {
		s = httptest.NewServer(h)
	}
	t.Cleanup(s.Close)
	return s, &got
}

type hubList struct {
	service.HubService
	hubs map[string]*model.Hub
	// closed are the hubs each user may not enter.
	closed map[string][]string
	// reread records the hubs read again after a groups refusal.
	reread *[]string
}

func (l hubList) ClosedTo(_ context.Context, hub, user string) error {
	if slices.Contains(l.closed[user], hub) {
		return bcode.ErrIdentityGroups.SetMessage(hub + " takes only members of one of these groups: eu-access")
	}
	return nil
}

func (l hubList) HubRefusedGroups(hub string) {
	if l.reread != nil {
		*l.reread = append(*l.reread, hub)
	}
}

func (l hubList) HubConnection(_ context.Context, name string) (*model.Hub, string, error) {
	if h, ok := l.hubs[name]; ok {
		return h, hubKey, nil
	}
	return nil, "", bcode.ErrHubNotFound
}

func forward(f http.Handler, method, path, token string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.ServeHTTP(rec, req)
	return rec
}

func TestHubForwarder(t *testing.T) {
	eu, euSeen := fakeHub(t, false)
	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL
	down.Close()
	f := NewHubForwarder(hubList{hubs: map[string]*model.Hub{
		"eu":   {Name: "eu", URL: eu.URL},
		"down": {Name: "down", URL: downURL},
	}}, identity{})
	fionnuala := accessToken(t, "fionnuala", time.Now().Add(time.Hour))

	t.Run("a key's call goes with the sets it is held to, for the hub to apply", func(t *testing.T) {
		UseServiceKeys(keys{}, &users{}, trust{})
		defer UseServiceKeys(nil, nil, nil)
		rec := forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", appsKey, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		got := (*euSeen)[len(*euSeen)-1]
		assert.Equal(t, "id:fionnuala:0123456789abcdef", got.identity)
		assert.Equal(t, "limit:applications-read:0123456789abcdef", got.limit)

		rec = forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", rulesKey, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "limit:applications-read+1 rules:0123456789abcdef", (*euSeen)[len(*euSeen)-1].limit, "with its own rules")
	})

	t.Run("a key held to the portal's own sets never reaches a hub", func(t *testing.T) {
		UseServiceKeys(keys{}, &users{}, trust{})
		defer UseServiceKeys(nil, nil, nil)
		before := len(*euSeen)
		rec := forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", hubsKey, nil)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, bcode.ErrServiceKeyAction.BusinessCode, businessCode(t, rec))
		assert.Equal(t, before, len(*euSeen), "refused here, so no hub makes an account for it")
	})

	t.Run("a signed-in user's call goes to the hub as them, with the hub's key", func(t *testing.T) {
		rec := forward(f, http.MethodGet, "/hubs/eu/api/v1/applications?project=shop", fionnuala, map[string]string{
			ActAsHeader:    "admin",
			IdentityHeader: "forged",
			JobHeader:      "forged",
			"Cookie":       "portal=secret",

			service.KeyLimitHeader: "forged",
			service.GroupsHeader:   "forged",

			service.BackgroundHeader: "true",
		})
		require.Equal(t, http.StatusOK, rec.Code)
		got := (*euSeen)[len(*euSeen)-1]
		assert.Equal(t, seen{path: "/api/v1/applications", query: "project=shop", auth: "Bearer " + hubKey, identity: "id:fionnuala:0123456789abcdef", groups: "groups:fionnuala:0123456789abcdef"}, got,
			"the portal token, a claimed name or identity and cookies never reach the hub; fionnuala's identity for that hub's key does")
		assert.Empty(t, rec.Header().Values("Set-Cookie"), "nor do the hub's cookies reach the browser")
	})

	t.Run("a CI job's call carries its own token beside the portal's note", func(t *testing.T) {
		UseTokenIntegrations(integrations{})
		defer UseTokenIntegrations(nil)
		job := providerToken("https://token.actions.githubusercontent.com", "repo:acme/shop:ref:refs/heads/main")
		rec := forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", job, map[string]string{JobHeader: "forged"})
		require.Equal(t, http.StatusOK, rec.Code)
		got := (*euSeen)[len(*euSeen)-1]
		assert.Equal(t, "Bearer "+hubKey, got.auth, "the hub's key, never the job's token as the caller")
		assert.Equal(t, job, got.job)
		assert.Equal(t, "id:ci-bot:0123456789abcdef", got.identity)
	})

	t.Run("plugin backends are forwarded the same way", func(t *testing.T) {
		rec := forward(f, http.MethodGet, "/hubs/eu/proxy/plugins/node-dashboard/api/v1/nodes", fionnuala, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		got := (*euSeen)[len(*euSeen)-1]
		assert.Equal(t, "/proxy/plugins/node-dashboard/api/v1/nodes", got.path)
		assert.Equal(t, "id:fionnuala:0123456789abcdef", got.identity)
	})

	t.Run("plugin files are public on the hub, so go with no key and no user", func(t *testing.T) {
		rec := forward(f, http.MethodGet, "/hubs/eu/public/plugins/node-dashboard/module.js", "", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		got := (*euSeen)[len(*euSeen)-1]
		assert.Equal(t, seen{path: "/public/plugins/node-dashboard/module.js"}, got)
	})

	t.Run("nobody signed in is refused before the hub is called", func(t *testing.T) {
		before := len(*euSeen)
		rec := forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", "", nil)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		rec = forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", hubKey, map[string]string{ActAsHeader: "admin"})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "a service key is the portal's to send, not the browser's")
		assert.Equal(t, before, len(*euSeen))
	})

	t.Run("an unknown hub is a 404", func(t *testing.T) {
		rec := forward(f, http.MethodGet, "/hubs/us/api/v1/applications", fionnuala, nil)
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, bcode.ErrHubNotFound.BusinessCode, businessCode(t, rec))
	})

	t.Run("a hub that's down is a 502 the UI can name", func(t *testing.T) {
		rec := forward(f, http.MethodGet, "/hubs/down/api/v1/applications", fionnuala, nil)
		assert.Equal(t, http.StatusBadGateway, rec.Code)
		assert.Equal(t, bcode.ErrHubUnreachable.BusinessCode, businessCode(t, rec))
	})
}

func TestHubForwarderTrustsTheHubsCA(t *testing.T) {
	hub, _ := fakeHub(t, true)
	caPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: hub.Certificate().Raw}))
	fionnuala := accessToken(t, "fionnuala", time.Now().Add(time.Hour))

	trusted := NewHubForwarder(hubList{hubs: map[string]*model.Hub{"eu": {Name: "eu", URL: hub.URL, CABundle: caPEM}}}, identity{})
	assert.Equal(t, http.StatusOK, forward(trusted, http.MethodGet, "/hubs/eu/api/v1/applications", fionnuala, nil).Code)

	untrusted := NewHubForwarder(hubList{hubs: map[string]*model.Hub{"eu": {Name: "eu", URL: hub.URL}}}, identity{})
	assert.Equal(t, http.StatusBadGateway, forward(untrusted, http.MethodGet, "/hubs/eu/api/v1/applications", fionnuala, nil).Code,
		"a hub's certificate is checked against its own CA bundle, or the system's")
}

func TestHubPath(t *testing.T) {
	for path, want := range map[string][3]string{
		"/hubs/eu/api/v1/applications":        {"eu", "/api/v1/applications", "forward"},
		"/hubs/eu/proxy/plugins/x/api":        {"eu", "/proxy/plugins/x/api", "forward"},
		"/hubs/eu/public/plugins/x/module.js": {"eu", "/public/plugins/x/module.js", "forward"},
		"/hubs/eu/applications/shop":          {"eu", "/applications/shop", "page"},
		"/hubs/eu":                            {"eu", "/", "page"},
		"/hubs/eu/public/build/main.js":       {"eu", "/public/build/main.js", "page"},
	} {
		hub, rest, fwd := HubPath(path)
		kind := "page"
		if fwd {
			kind = "forward"
		}
		assert.Equal(t, want, [3]string{hub, rest, kind}, path)
	}
}

func TestTheForwarderKeepsUsersOutOfHubsTheirGroupsDoNotOpen(t *testing.T) {
	eu, euSeen := fakeHub(t, false)
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"BusinessCode":26025,"Message":"this hub takes only members of one of these groups: ap-access"}`))
	}))
	t.Cleanup(refusing.Close)
	var reread []string
	f := NewHubForwarder(hubList{hubs: map[string]*model.Hub{
		"eu": {Name: "eu", URL: eu.URL},
		"ap": {Name: "ap", URL: refusing.URL},
	}, closed: map[string][]string{"dubhaltach": {"eu"}}, reread: &reread}, identity{})

	rec := forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", accessToken(t, "dubhaltach", time.Now().Add(time.Hour)), nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "eu-access", "the portal says which groups would do")
	assert.Empty(t, *euSeen, "and never calls the hub")

	rec = forward(f, http.MethodGet, "/hubs/ap/api/v1/applications", accessToken(t, "dubhaltach", time.Now().Add(time.Hour)), nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "ap-access", "a hub's own refusal reaches the user")
	assert.Equal(t, []string{"ap"}, reread, "and has the portal read that hub's groups again")
}
