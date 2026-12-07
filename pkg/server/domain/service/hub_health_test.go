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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// healthHub is a fake hub's system_info, answering only its own key.
func healthHub(t *testing.T, key string, up *atomic.Bool, actAs *atomic.Value) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actAs.Store(r.Header.Get("X-VelaUX-Act-As"))
		switch {
		case !up.Load():
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.URL.Path != "/api/v1/system_info":
			w.WriteHeader(http.StatusNotFound)
		case r.Header.Get("Authorization") != "Bearer "+key:
			w.WriteHeader(http.StatusUnauthorized)
		default:
			_, _ = w.Write([]byte(`{"systemVersion":{"velaVersion":"v1.11.0","gitVersion":"abc","kubeVelaVersion":"1.12.0"}}`))
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func healthOf(t *testing.T, svc *hubServiceImpl, name string) *apisv1.HubHealth {
	t.Helper()
	hub, err := svc.GetHub(context.Background(), name)
	require.NoError(t, err)
	return hub.Health
}

func TestHubHealth(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	var up atomic.Bool
	var actAs atomic.Value
	up.Store(true)
	eu := healthHub(t, euKey, &up, &actAs)
	_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)

	assert.Nil(t, healthOf(t, svc, "eu"), "no health until the first check")

	svc.CheckHubs(ctx)
	h := healthOf(t, svc, "eu")
	require.NotNil(t, h)
	assert.True(t, h.Reachable)
	assert.Equal(t, "1.12.0", h.KubeVelaVersion, "the KubeVela the hub runs on, not the one VelaUX was built with")
	require.NotNil(t, h.LastSeen)
	assert.Equal(t, "", actAs.Load(), "a health check names no user")
	seen := h.LastSeen

	up.Store(false)
	svc.CheckHubs(ctx)
	h = healthOf(t, svc, "eu")
	assert.False(t, h.Reachable)
	assert.NotEmpty(t, h.Error)
	assert.Equal(t, *seen, *h.LastSeen, "last seen stays at the last time it answered")
	assert.Equal(t, "1.12.0", h.KubeVelaVersion, "and so does the version it last reported")

	list, err := svc.ListHubs(ctx)
	require.NoError(t, err)
	require.NotNil(t, list.Hubs[0].Health, "the list carries health too")
}

func TestHubHealthRefusedKey(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	var up atomic.Bool
	var actAs atomic.Value
	up.Store(true)
	eu := healthHub(t, "vsk_0123456789abcdef_other", &up, &actAs)
	_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)

	svc.CheckHubs(ctx)
	h := healthOf(t, svc, "eu")
	assert.False(t, h.Reachable, "a hub that refuses the key can't be used")
	assert.Contains(t, h.Error, "key", "and says it was the key")

	b, err := json.Marshal(h)
	require.NoError(t, err)
	assert.NotContains(t, string(b), "lastSeen", "a hub never seen has no last seen time")
}

func TestHubHealthForgottenWithTheHub(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	var up atomic.Bool
	var actAs atomic.Value
	up.Store(true)
	eu := healthHub(t, euKey, &up, &actAs)
	_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)
	svc.CheckHubs(ctx)
	require.NoError(t, svc.DeleteHub(ctx, "eu"))
	_, err = svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)
	assert.Nil(t, healthOf(t, svc, "eu"), "a hub added again starts unchecked")
}

// keyHub is a hub that knows its keys' expiry and rotates them.
type keyHub struct {
	mu      sync.Mutex
	expires map[string]time.Time
	created map[string]time.Time
	rotated int
	// trust is what the hub trusts its portal with; nil is a hub too old to say.
	trust *apisv1.PortalTrust
	// served counts the calls the hub has answered.
	served int
}

func (k *keyHub) calls() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.served
}

func (k *keyHub) serve(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k.mu.Lock()
		k.served++
		defer k.mu.Unlock()
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		exp, ok := k.expires[key]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/api/v1/system_info":
			_, _ = w.Write([]byte(`{"systemVersion":{"kubeVelaVersion":"1.12.0"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/service_keys/self":
			_ = json.NewEncoder(w).Encode(apisv1.ServiceKeyBase{ID: "k", CreateTime: k.created[key], ExpiresAt: exp})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/service_keys/self/trust" && k.trust != nil:
			_ = json.NewEncoder(w).Encode(k.trust)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/service_keys/self/rotate":
			if r.Header.Get("Content-Type") != "application/json" {
				// As VelaUX's API does, a POST must say it sends JSON.
				w.WriteHeader(http.StatusNotAcceptable)
				return
			}
			k.rotated++
			next := fmt.Sprintf("vsk_%016d_new", k.rotated)
			k.expires[next] = time.Now().Add(DefaultServiceKeyLifetime)
			k.created[next] = time.Now()
			k.expires[key] = time.Now().Add(time.Hour)
			_ = json.NewEncoder(w).Encode(apisv1.CreateServiceKeyResponse{Key: next, ServiceKeyBase: apisv1.ServiceKeyBase{CreateTime: k.created[next], ExpiresAt: k.expires[next]}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestPortalFlagsHubsThatDoNotTrustIt(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	require.NoError(t, cli.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: DexConfigSecret, Namespace: "vela-system"},
		Data:       map[string][]byte{secretDexConfigKey: []byte("issuer: https://portal.example.com/dex\nstaticClients:\n- id: velaux\n  secret: s\n")},
	}))
	const portalKey = "cG9ydGFsLWtleQ=="
	sso := apisv1.PortalTrust{Issuer: "https://portal.example.com/dex", Audience: "velaux", PortalKey: portalKey}
	for name, trust := range map[string]*apisv1.PortalTrust{
		"good":       &sso,
		"local-only": {PortalKey: portalKey},
		"other-key":  {Issuer: sso.Issuer, Audience: sso.Audience, PortalKey: "b3RoZXI="},
		"names":      {Issuer: sso.Issuer, Audience: sso.Audience, PortalKey: portalKey, AllowNames: true},
		"view-roles": {Issuer: sso.Issuer, Audience: sso.Audience, PortalKey: portalKey, PortalRoles: model.PortalRolesView},
		"all-roles":  {Issuer: sso.Issuer, Audience: sso.Audience, PortalKey: portalKey, PortalRoles: model.PortalRolesAll},
		"old":        nil,
	} {
		hub := &keyHub{expires: map[string]time.Time{euKey: time.Now().Add(60 * 24 * time.Hour)}, created: map[string]time.Time{euKey: time.Now()}, trust: trust}
		_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: name, URL: hub.serve(t).URL, Key: euKey})
		require.NoError(t, err)
	}
	svc.CheckHubs(ctx)

	issues := func(name string) string {
		h, err := svc.GetHub(ctx, name)
		require.NoError(t, err)
		return strings.Join(h.TrustIssues, "; ")
	}
	checked := func(name string) bool {
		h, err := svc.GetHub(ctx, name)
		require.NoError(t, err)
		return h.TrustChecked
	}
	assert.Empty(t, issues("good"))
	assert.True(t, checked("good"), "a hub whose trust matches is known to")
	assert.Empty(t, issues("old"), "a hub too old to say is not flagged")
	assert.False(t, checked("old"), "nor said to be fine")
	assert.Contains(t, issues("local-only"), "login provider", "a hub that refuses people signed in here with SSO")
	assert.Contains(t, issues("other-key"), "portal's key", "a hub that refuses people with local accounts here")
	assert.Contains(t, issues("names"), "without proof", "a hub that lets the portal name anyone")
	assert.Empty(t, issues("view-roles"), "view-only roles hold no secrets and change nothing")
	assert.Contains(t, issues("all-roles"), "every platform role, admin included, on this portal's word")

	local, err := svc.GetHub(ctx, "local-only")
	require.NoError(t, err)
	_, err = svc.UpdateHub(ctx, "local-only", apisv1.UpdateHubRequest{URL: local.URL, Key: euKey})
	require.NoError(t, err)
	assert.Empty(t, issues("local-only"), "a hub whose key changed is not known until checked again")
}

func TestHubKeysAreRenewedBeforeTheyExpire(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	svc.RenewAt = 50
	day := 24 * time.Hour
	now := time.Now()
	// eu's key is a quarter through a 20 day life, with 15 days left: kept.
	// us's is three fifths through a 200 day life, with 80 days left: replaced.
	far, soon := now.Add(15*day), now.Add(80*day)
	const oldKey = "vsk_0000000000000000_old"
	hub := &keyHub{
		expires: map[string]time.Time{euKey: far, euKeyNew: soon, oldKey: {}},
		created: map[string]time.Time{euKey: now.Add(-5 * day), euKeyNew: now.Add(-120 * day)},
	}
	url := hub.serve(t).URL
	_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: url, Key: euKey})
	require.NoError(t, err)
	_, err = svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "us", URL: url, Key: euKeyNew})
	require.NoError(t, err)

	_, err = svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "old", URL: url, Key: oldKey})
	require.NoError(t, err)

	svc.CheckHubs(ctx)

	old, err := svc.GetHub(ctx, "old")
	require.NoError(t, err)
	assert.True(t, old.KeyNeverEnds, "a key made before keys had an end is said to have none")
	assert.Nil(t, old.KeyExpiresAt)
	svc.CheckHubs(ctx)
	old, err = svc.GetHub(ctx, "old")
	require.NoError(t, err)
	assert.True(t, old.KeyNeverEnds, "and is remembered, not asked again")

	eu, err := svc.GetHub(ctx, "eu")
	require.NoError(t, err)
	require.NotNil(t, eu.KeyExpiresAt, "the portal learns when each hub's key ends")
	assert.WithinDuration(t, far, *eu.KeyExpiresAt, time.Second)
	assert.Equal(t, euKey, secretKey(t, cli, "eu"), "a key less than RenewAt percent through its life is kept, however near its end")

	us, err := svc.GetHub(ctx, "us")
	require.NoError(t, err)
	assert.Equal(t, "vsk_0000000000000001_new", secretKey(t, cli, "us"), "a key more than RenewAt percent through its life is replaced, however far its end")
	require.NotNil(t, us.KeyExpiresAt)
	assert.WithinDuration(t, time.Now().Add(DefaultServiceKeyLifetime), *us.KeyExpiresAt, time.Minute)
	assert.True(t, us.Health.Reachable)

	svc.CheckHubs(ctx)
	assert.Equal(t, 1, hub.rotated, "and only once")

	_, err = svc.UpdateHub(ctx, "eu", apisv1.UpdateHubRequest{URL: url, Key: euKeyNew})
	require.NoError(t, err)
	eu, err = svc.GetHub(ctx, "eu")
	require.NoError(t, err)
	assert.Nil(t, eu.KeyExpiresAt, "a new key's end is not known until it is checked")
}
