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
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// mutRefused checks req, and that it was refused with want and nothing else.
func mutRefused(t *testing.T, req *http.Request, want *bcode.Bcode, msg string) {
	t.Helper()
	rec := httptest.NewRecorder()
	assert.False(t, authTokenCheck(req, rec), msg)
	assert.Equal(t, int(want.HTTPCode), rec.Code, msg)
	assert.Equal(t, want.BusinessCode, businessCode(t, rec), msg)
	assert.Nil(t, req.Context().Value(&apis.CtxKeyUser), msg)
}

func TestAMalformedAuthorizationHeaderIsRefusedEvenWithAViewToken(t *testing.T) {
	withSessions(t, parsingSessions{})
	token := accessToken(t, "admin", time.Now().Add(time.Hour))
	for _, header := range []string{"Bearer", "Bearer " + token + " extra", token} {
		req := httptest.NewRequest(http.MethodGet, "/view/cloudshell?token="+token, nil)
		req.Header.Set("Authorization", header)
		mutRefused(t, req, bcode.ErrNotAuthorized, header)
	}
}

func TestEachRefusalOfABearerTokenIsOneAnswer(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
	mutRefused(t, req, bcode.ErrNotAuthorized, "no token at all")

	req = httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
	req.Header.Set("Authorization", "Bearer "+service.ScimSecretPrefix+"0123456789abcdef_secret")
	mutRefused(t, req, bcode.ErrScimSecretElsewhere, "a SCIM secret belongs on the SCIM routes")

	withSessions(t, nil)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken(t, "admin", time.Now().Add(time.Hour)))
	mutRefused(t, req, bcode.ErrNotAuthorized, "no session check wired")
}

func TestAProviderTokenIsRefusedWhereNoIntegrationIsWired(t *testing.T) {
	UseTokenIntegrations(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
	req.Header.Set("Authorization", "Bearer "+providerToken("https://token.actions.githubusercontent.com", "repo:acme/shop:ref:refs/heads/main"))
	mutRefused(t, req, bcode.ErrTokenUntrusted, "a provider token with no integration")
}

func TestAViewCookieIsSecureOnlyOverHTTPS(t *testing.T) {
	withSessions(t, parsingSessions{})
	token := accessToken(t, "admin", time.Now().Add(time.Hour))
	secure := func(tlsOn bool, proto string) bool {
		req := httptest.NewRequest(http.MethodGet, "/view/cloudshell?token="+token, nil)
		if tlsOn {
			req.TLS = &tls.ConnectionState{}
		}
		if proto != "" {
			req.Header.Set("X-Forwarded-Proto", proto)
		}
		rec := httptest.NewRecorder()
		require.True(t, authTokenCheck(req, rec))
		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		return cookies[0].Secure
	}
	assert.False(t, secure(false, ""), "plain http")
	assert.False(t, secure(false, "http"), "a proxy saying http")
	assert.True(t, secure(false, "https"), "a proxy ending TLS")
	assert.True(t, secure(true, ""), "TLS here")
}

func TestAPortalKeyPostsAsItselfOnlyToRotate(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	for _, path := range []string{"/api/v1/applications", "/api/v1/service_keys/self", "/api/v1/system_info"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		mutRefused(t, req, bcode.ErrActAsRequired, "POST "+path)
	}
	for _, path := range []string{"/api/v1/service_keys/self/rotate", "/api/v1/service_keys/self/trust"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		if path == "/api/v1/service_keys/self/rotate" {
			mutRefused(t, req, bcode.ErrActAsRequired, "GET "+path)
		} else {
			assert.True(t, authTokenCheck(req, httptest.NewRecorder()), "GET "+path)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/service_keys/self/rotate", nil)
	req.Header.Set("Authorization", "Bearer "+portalKey)
	assert.True(t, authTokenCheck(req, httptest.NewRecorder()))
}

func TestEveryServiceKeyIsRefusedUntilAllItsChecksAreWired(t *testing.T) {
	defer UseServiceKeys(nil, nil, nil)
	for name, wire := range map[string]func(){
		"no acting users": func() { UseServiceKeys(keys{}, nil, trust{}) },
		"no portal trust": func() { UseServiceKeys(keys{}, &users{}, nil) },
		"no keys":         func() { UseServiceKeys(nil, &users{}, trust{}) },
	} {
		wire()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+appsKey)
		mutRefused(t, req, bcode.ErrServiceKeyInvalid, name)
	}
}

func TestAPortalCallIsInTheBackgroundOnlyWhenItSaysSo(t *testing.T) {
	UseServiceKeys(keys{}, &users{}, trust{})
	defer UseServiceKeys(nil, nil, nil)
	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		req.Header.Set("Authorization", "Bearer "+portalKey)
		req.Header.Set(IdentityHeader, "good")
		if value != "" {
			req.Header.Set(service.BackgroundHeader, value)
		}
		require.True(t, authTokenCheck(req, httptest.NewRecorder()))
		assert.Equal(t, want, service.InBackground(req.Context()), "header %q", value)
	}
}
