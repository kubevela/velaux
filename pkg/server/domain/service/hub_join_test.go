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
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestHubsJoinWithAToken(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	created, err := svc.CreateJoinToken(ctx, "admin")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(created.Token, JoinTokenPrefix))
	assert.WithinDuration(t, time.Now().Add(joinTokenLifetime), created.ExpiresAt, time.Minute)

	join := apisv1.JoinHubRequest{Token: created.Token, Name: "eu", Labels: map[string]string{"region": "eu"}, URL: "https://velaux.eu.example.com", Key: euKey}
	trust, err := svc.JoinHub(ctx, join)
	require.NoError(t, err)
	assert.Equal(t, "cG9ydGFsLWtleQ==", trust.PortalKey, "the hub learns what to trust from the answer")
	hub, err := svc.GetHub(ctx, "eu")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"region": "eu"}, hub.Labels)
	assert.Equal(t, euKey, secretKey(t, cli, "eu"))

	join.Name = "eu-again"
	_, err = svc.JoinHub(ctx, join)
	assert.Equal(t, bcode.ErrJoinTokenInvalid, err, "a token joins one hub")

	for name, token := range map[string]string{
		"not a token":  "nope",
		"wrong secret": strings.SplitN(created.Token, "_", 3)[0] + "_" + strings.SplitN(created.Token, "_", 3)[1] + "_wrong",
	} {
		_, err := svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: token, Name: "x", URL: "https://x.example.com", Key: euKey})
		assert.Equal(t, bcode.ErrJoinTokenInvalid, err, name)
	}

	old, err := svc.CreateJoinToken(ctx, "admin")
	require.NoError(t, err)
	stored := &model.JoinToken{ID: strings.SplitN(old.Token, "_", 3)[1]}
	require.NoError(t, svc.Store.Get(ctx, stored))
	stored.ExpiresAt = time.Now().Add(-time.Second)
	require.NoError(t, svc.Store.Put(ctx, stored))
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: old.Token, Name: "us", URL: "https://us.example.com", Key: euKey})
	assert.Equal(t, bcode.ErrJoinTokenInvalid, err, "an ended token")

	bad, err := svc.CreateJoinToken(ctx, "admin")
	require.NoError(t, err)
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: bad.Token, Name: "us", URL: "http://us.example.com", Key: euKey})
	assert.Equal(t, bcode.ErrHubURLInvalid, err, "a join is held to the same rules as adding a hub")
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: bad.Token, Name: "us", URL: "https://us.example.com", Key: euKey})
	assert.NoError(t, err, "and a refused join leaves the token unused")
}

func TestAKeyLimitedByLabelsSeesAndChangesOnlyThoseHubs(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	for name, env := range map[string]string{"ci-1": "ci", "prod-1": "prod"} {
		_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: name, URL: "https://" + name + ".example.com", Key: euKey, Labels: map[string]string{"env": env}})
		require.NoError(t, err)
	}
	limited := WithHubLabels(ctx, []string{"env=ci"})

	list, err := svc.ListHubs(limited)
	require.NoError(t, err)
	require.Len(t, list.Hubs, 1)
	assert.Equal(t, "ci-1", list.Hubs[0].Name)
	_, err = svc.GetHub(limited, "prod-1")
	assert.Equal(t, bcode.ErrHubNotFound, err, "a hub outside its labels is not one it can know of")
	_, err = svc.UpdateHub(limited, "prod-1", apisv1.UpdateHubRequest{URL: "https://prod-1.example.com", Labels: map[string]string{"env": "ci"}})
	assert.Equal(t, bcode.ErrHubNotFound, err, "nor bring into them")
	assert.Equal(t, bcode.ErrHubNotFound, svc.DeleteHub(limited, "prod-1"))
	_, err = svc.UpdateHub(limited, "ci-1", apisv1.UpdateHubRequest{URL: "https://ci-1.example.com", Labels: map[string]string{"env": "prod"}})
	assert.Equal(t, bcode.ErrServiceKeyHubLabels, err, "nor move out of them")
	_, err = svc.CreateHub(limited, apisv1.CreateHubRequest{Name: "other", URL: "https://other.example.com", Key: euKey})
	assert.Equal(t, bcode.ErrServiceKeyHubLabels, err, "and adds only hubs carrying them")

	token, err := svc.CreateJoinToken(limited, "admin")
	require.NoError(t, err)
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: token.Token, Name: "ci-2", URL: "https://ci-2.example.com", Key: euKey, Labels: map[string]string{"env": "prod"}})
	assert.Equal(t, bcode.ErrServiceKeyHubLabels, err, "a join token it mints registers only hubs carrying its labels")
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: token.Token, Name: "ci-2", URL: "https://ci-2.example.com", Key: euKey, Labels: map[string]string{"env": "ci", "region": "eu"}})
	assert.NoError(t, err, "and a refused hub leaves it unused")

	all, err := svc.ListHubs(ctx)
	require.NoError(t, err)
	assert.Len(t, all.Hubs, 3, "a person, or a key with no labels, sees every hub")
}

func TestAJoinTokenJoinsOneHubWhenUsedAtOnce(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	created, err := svc.CreateJoinToken(ctx, "admin")
	require.NoError(t, err)

	var wg sync.WaitGroup
	var mu sync.Mutex
	joined := 0
	start := make(chan struct{})
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: created.Token, Name: fmt.Sprintf("hub-%d", i), URL: "https://velaux.example.com", Key: euKey})
			if err == nil {
				mu.Lock()
				joined++
				mu.Unlock()
			} else {
				assert.Equal(t, bcode.ErrJoinTokenInvalid, err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	assert.Equal(t, 1, joined, "hubs joining with one token at the same moment: one gets in")
	list, err := svc.ListHubs(ctx)
	require.NoError(t, err)
	assert.Len(t, list.Hubs, 1)
}

// fakePortalKey is an Ed25519 public key, base64.
const fakePortalKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

// fakePortal is a portal's join endpoint, answering with what to trust.
type fakePortal struct {
	mu     sync.Mutex
	joins  []apisv1.JoinHubRequest
	status int
}

func (f *fakePortal) serve(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(f.handler())
	t.Cleanup(s.Close)
	return s
}

// serveTLS is the portal over https, with a certificate of its own CA.
func (f *fakePortal) serveTLS(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewTLSServer(f.handler())
	t.Cleanup(s.Close)
	return s
}

func (f *fakePortal) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/hub_join" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req apisv1.JoinHubRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.joins = append(f.joins, req)
		if f.status != 0 {
			w.WriteHeader(f.status)
			_ = json.NewEncoder(w).Encode(bcode.ErrJoinTokenInvalid)
			return
		}
		_ = json.NewEncoder(w).Encode(apisv1.PortalTrust{PortalKey: fakePortalKey})
	})
}

func TestAHubJoinsAPortalWhoseCertificateItIsGivenTheCAOf(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	portal := (&fakePortal{}).serveTLS(t)
	join := JoinConfig{PortalURL: portal.URL, Token: "vjt_1_s", Name: "local", URL: "https://velaux-server.vela-system.svc:8443"}

	assert.Error(t, trust.JoinPortal(ctx, join), "a certificate from a CA the hub was not given")

	join.PortalCABundle = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: portal.Certificate().Raw}))
	require.NoError(t, trust.JoinPortal(ctx, join))
	got, err := trust.GetPortalTrust(ctx)
	require.NoError(t, err)
	assert.Equal(t, fakePortalKey, got.PortalKey)
}

func TestAnUnreadablePortalCABundleIsRefused(t *testing.T) {
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	err := trust.JoinPortal(context.Background(), JoinConfig{PortalURL: "https://portal.example.com", PortalCABundle: "not pem", Name: "local", URL: "https://hub.example.com"})
	assert.ErrorContains(t, err, "--portal-ca-bundle")
}

func TestHubJoinsItsPortal(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	portal := &fakePortal{status: http.StatusUnauthorized}
	url := portal.serve(t).URL
	join := JoinConfig{PortalURL: url, Token: "vjt_1_s", Name: "eu", URL: "https://velaux.eu.example.com", Labels: map[string]string{"env": "prod"}, AllowedFrom: []string{"10.0.0.0/8"}}

	err := trust.JoinPortal(ctx, join)
	assert.Error(t, err)
	list, err := keys.ListServiceKeys(ctx)
	require.NoError(t, err)
	assert.Empty(t, list.Keys, "a refused join leaves no key behind")

	portal.status = 0
	require.NoError(t, trust.JoinPortal(ctx, join))
	require.Len(t, portal.joins, 2)
	sent := portal.joins[1]
	assert.Equal(t, "vjt_1_s", sent.Token)
	assert.Equal(t, "eu", sent.Name)
	assert.Equal(t, map[string]string{"env": "prod"}, sent.Labels)
	assert.True(t, strings.HasPrefix(sent.Key, ServiceKeyPrefix), "a key the hub made for the portal")
	list, err = keys.ListServiceKeys(ctx)
	require.NoError(t, err)
	require.Len(t, list.Keys, 1)
	assert.Equal(t, []string{"10.0.0.0/8"}, list.Keys[0].AllowedFrom)

	got, err := trust.GetPortalTrust(ctx)
	require.NoError(t, err)
	assert.Equal(t, fakePortalKey, got.PortalKey, "the hub trusts the portal it joined")

	require.NoError(t, trust.JoinPortal(ctx, join))
	assert.Len(t, portal.joins, 2, "a hub joins its portal once")
}

func TestJoiningKeepsTheHubsConnectors(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys, installConnectors: []string{"okta-eu"}}
	require.NoError(t, trust.Init(ctx))
	url := (&fakePortal{}).serve(t).URL

	require.NoError(t, trust.JoinPortal(ctx, JoinConfig{PortalURL: url, Token: "vjt_1_s", Name: "eu", URL: "https://velaux.eu.example.com"}))
	got, err := trust.GetPortalTrust(ctx)
	require.NoError(t, err)
	assert.Equal(t, fakePortalKey, got.PortalKey)
	assert.Equal(t, []string{"okta-eu"}, got.AllowedConnectors, "which sign-ins the hub takes is the hub's to say, not the portal's")
}

func TestJoiningKeepsTheHubsRequiredGroups(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys, installGroups: []string{"eu-access"}}
	require.NoError(t, trust.Init(ctx))
	url := (&fakePortal{}).serve(t).URL

	require.NoError(t, trust.JoinPortal(ctx, JoinConfig{PortalURL: url, Token: "vjt_1_s", Name: "eu", URL: "https://velaux.eu.example.com"}))
	got, err := trust.GetPortalTrust(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"eu-access"}, got.RequiredGroups, "who the hub takes is the hub's to say, not the portal's")
}

// A join is refused while the portal cannot reach the hub with the key it
// brings, and the token stays good for when it can.
func TestAJoinWaitsUntilThePortalReachesTheHub(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	created, err := svc.CreateJoinToken(ctx, "admin")
	require.NoError(t, err)
	var reached []string
	svc.Reach = func(_ context.Context, hub *model.Hub, key string) error {
		reached = append(reached, hub.URL+" "+key)
		return errors.New("connection refused")
	}
	join := apisv1.JoinHubRequest{Token: created.Token, Name: "eu", URL: "https://velaux.eu.example.com", Key: euKey}
	_, err = svc.JoinHub(ctx, join)
	var b *bcode.Bcode
	require.ErrorAs(t, err, &b)
	assert.Equal(t, bcode.ErrHubUnreachable.BusinessCode, b.BusinessCode)
	assert.Contains(t, b.Message, "connection refused", "the hub is told why")
	assert.Equal(t, []string{"https://velaux.eu.example.com " + euKey}, reached, "with the key it brought")
	list, err := svc.ListHubs(ctx)
	require.NoError(t, err)
	assert.Empty(t, list.Hubs)

	svc.Reach = func(context.Context, *model.Hub, string) error { return nil }
	_, err = svc.JoinHub(ctx, join)
	require.NoError(t, err, "the token was put back")
}

// A portal that cannot reach the hub yet is tried again; a refusal is final.
func TestAHubTriesAgainWhileThePortalCannotReachIt(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	portal := &fakePortal{status: http.StatusBadGateway}
	join := JoinConfig{PortalURL: portal.serve(t).URL, Token: "vjt_1_s", Name: "eu", URL: "https://velaux.eu.example.com"}
	err := trust.JoinPortal(ctx, join)
	require.Error(t, err)
	var refused *JoinRefusedError
	assert.False(t, errors.As(err, &refused), "not yet is not no: %v", err)
	list, err := keys.ListServiceKeys(ctx)
	require.NoError(t, err)
	assert.Empty(t, list.Keys, "and it leaves no key behind")
}

func TestAJoinedHubNeedsNoTokenAndAnUnjoinedOneWaitsForOne(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	portal := &fakePortal{}
	join := JoinConfig{PortalURL: portal.serve(t).URL, Name: "local", URL: "https://velaux-server.vela-system.svc:8443"}

	assert.ErrorIs(t, trust.JoinPortal(ctx, join), ErrNoJoinToken)
	assert.Empty(t, portal.joins, "nothing is sent without a token")

	join.Token = "vjt_1_s"
	require.NoError(t, trust.JoinPortal(ctx, join))
	join.Token = ""
	assert.NoError(t, trust.JoinPortal(ctx, join), "a hub that has joined needs no token after a restart")
}

func TestAHubGivenANewJoinTokenJoinsAgain(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	portal := &fakePortal{}
	join := JoinConfig{PortalURL: portal.serve(t).URL, Name: "eu-1", URL: "https://eu-1.example.com", Token: "vjt_1_s"}
	require.NoError(t, trust.JoinPortal(ctx, join))

	require.NoError(t, trust.JoinPortal(ctx, join))
	assert.Len(t, portal.joins, 1, "the token it joined with is spent: a restart sends nothing")

	join.Token = "vjt_2_s"
	require.NoError(t, trust.JoinPortal(ctx, join), "a hub the portal removed comes back with a new token")
	assert.Len(t, portal.joins, 2)

	list, err := keys.ListServiceKeys(ctx)
	require.NoError(t, err)
	var portalKeys int
	for _, k := range list.Keys {
		if k.Scope == model.ServiceKeyScopePortal {
			portalKeys++
		}
	}
	assert.Equal(t, 1, portalKeys, "the key the portal no longer holds goes with the old join")
}

func TestAHubThatJoinedBeforeItsTokenWasRecordedStaysJoined(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	portal := &fakePortal{}
	url := portal.serve(t).URL
	joined := model.NewPortalTrust()
	joined.JoinedPortal = url
	require.NoError(t, store.Add(ctx, joined))

	require.NoError(t, trust.JoinPortal(ctx, JoinConfig{PortalURL: url, Name: "eu-1", URL: "https://eu-1.example.com", Token: "vjt_1_spent"}))
	assert.Empty(t, portal.joins, "the token it still holds is the one it joined with, spent")
}

func TestJoiningAgainKeepsAPortalKeyMadeByHand(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	portal := &fakePortal{}
	join := JoinConfig{PortalURL: portal.serve(t).URL, Name: "eu-1", URL: "https://eu-1.example.com", Token: "vjt_1_s"}
	require.NoError(t, trust.JoinPortal(ctx, join))
	byHand, err := keys.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "added-by-hand", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)

	join.Token = "vjt_2_s"
	require.NoError(t, trust.JoinPortal(ctx, join))

	assert.ElementsMatch(t, []string{byHand.ID, joinedKey(t, store)}, portalKeyIDs(t, keys), "only the earlier join's key goes")
}

func TestJoiningAnotherPortalDropsTheFirstPortalsKey(t *testing.T) {
	ctx := context.Background()
	keys, store := serviceKeys(t)
	trust := &portalTrustServiceImpl{Store: store, ServiceKeys: keys}
	a, b := &fakePortal{}, &fakePortal{}
	require.NoError(t, trust.JoinPortal(ctx, JoinConfig{PortalURL: a.serve(t).URL, Name: "eu-1", URL: "https://eu-1.example.com", Token: "vjt_1_s"}))

	require.NoError(t, trust.JoinPortal(ctx, JoinConfig{PortalURL: b.serve(t).URL, Name: "eu-1", URL: "https://eu-1.example.com", Token: "vjt_2_s"}))

	assert.Equal(t, []string{joinedKey(t, store)}, portalKeyIDs(t, keys), "the first portal no longer holds this hub")
}

func joinedKey(t *testing.T, store datastore.DataStore) string {
	t.Helper()
	trust := model.NewPortalTrust()
	require.NoError(t, store.Get(context.Background(), trust))
	return trust.JoinedKey
}

func portalKeyIDs(t *testing.T, keys *serviceKeyServiceImpl) []string {
	t.Helper()
	list, err := keys.ListServiceKeys(context.Background())
	require.NoError(t, err)
	ids := []string{}
	for _, k := range list.Keys {
		if k.Scope == model.ServiceKeyScopePortal {
			ids = append(ids, k.ID)
		}
	}
	return ids
}
