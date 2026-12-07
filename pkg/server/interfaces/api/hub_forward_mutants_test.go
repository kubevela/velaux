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
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// mutFailingIdentity is identity, failing the one proof named in fail.
type mutFailingIdentity struct {
	identity
	fail string
}

func (m mutFailingIdentity) IdentityFor(ctx context.Context, user, keyID string) (string, error) {
	if m.fail == "identity" {
		return "", bcode.ErrIdentityInvalid
	}
	return m.identity.IdentityFor(ctx, user, keyID)
}

func (m mutFailingIdentity) GroupsFor(ctx context.Context, user, keyID string) (string, error) {
	if m.fail == "groups" {
		return "", bcode.ErrIdentityInvalid
	}
	return m.identity.GroupsFor(ctx, user, keyID)
}

func (m mutFailingIdentity) LimitFor(ctx context.Context, sets []string, rules []model.PermissionRule, keyID string) (string, error) {
	if m.fail == "limit" {
		return "", bcode.ErrIdentityInvalid
	}
	return m.identity.LimitFor(ctx, sets, rules, keyID)
}

func TestTheForwarderAnswersWithTheErrorWhenItCannotProveTheCaller(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	fionnuala := accessToken(t, "fionnuala", time.Now().Add(time.Hour))
	for _, c := range []struct{ fail, token string }{
		{"identity", fionnuala},
		{"groups", fionnuala},
		{"limit", appsKey},
	} {
		eu, euSeen := fakeHub(t, false)
		f := NewHubForwarder(hubList{hubs: map[string]*model.Hub{"eu": {Name: "eu", URL: eu.URL}}}, mutFailingIdentity{fail: c.fail})
		rec := forward(f, http.MethodGet, "/hubs/eu/api/v1/applications", c.token, nil)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, c.fail)
		assert.Equal(t, bcode.ErrIdentityInvalid.BusinessCode, businessCode(t, rec), c.fail)
		assert.Empty(t, *euSeen, "the hub is never called without the %s proof", c.fail)
	}
}

func TestTheForwarderAnswersWithTheErrorForAHubItCannotReach(t *testing.T) {
	fionnuala := accessToken(t, "fionnuala", time.Now().Add(time.Hour))
	f := NewHubForwarder(hubList{hubs: map[string]*model.Hub{
		"bad-url": {Name: "bad-url", URL: "://no-scheme"},
		"bad-ca":  {Name: "bad-ca", URL: "https://hub.example.com", CABundle: "not a certificate"},
	}}, identity{})

	rec := forward(f, http.MethodGet, "/hubs/bad-url/api/v1/applications", fionnuala, nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, bcode.ErrHubURLInvalid.BusinessCode, businessCode(t, rec))

	rec = forward(f, http.MethodGet, "/hubs/bad-ca/api/v1/applications", fionnuala, nil)
	assert.Equal(t, http.StatusInternalServerError, rec.Code, "a CA bundle with no certificate is an error, not an empty answer")
}

func TestOnlyAHubsGroupsRefusalHasThePortalReadItsGroupsAgain(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		body   string
	}{
		{"a refusal for another reason", http.StatusForbidden, `{"BusinessCode":26009,"Message":"sign in again"}`},
		{"a refusal that is not JSON", http.StatusForbidden, `forbidden`},
		{"a groups code on a call that went through", http.StatusOK, `{"BusinessCode":26025}`},
	} {
		hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		var reread []string
		f := NewHubForwarder(hubList{hubs: map[string]*model.Hub{"ap": {Name: "ap", URL: hub.URL}}, reread: &reread}, identity{})
		rec := forward(f, http.MethodGet, "/hubs/ap/api/v1/applications", accessToken(t, "dubhaltach", time.Now().Add(time.Hour)), nil)
		hub.Close()
		assert.Equal(t, c.status, rec.Code, c.name)
		assert.Equal(t, c.body, rec.Body.String(), "%s reaches the user whole", c.name)
		assert.Empty(t, reread, c.name)
	}
}
