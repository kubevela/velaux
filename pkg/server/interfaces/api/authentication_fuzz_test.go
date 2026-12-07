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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// fzVerifier names which check a bearer token was given to.
type fzVerifier string

const (
	fzNone        fzVerifier = "none"
	fzServiceKey  fzVerifier = "service key"
	fzProvider    fzVerifier = "provider token"
	fzSessionJWT  fzVerifier = "session"
	fzMoreThanOne fzVerifier = "more than one"
)

// fzCalls records which checks saw a token; each refuses every token.
type fzCalls struct{ seen []fzVerifier }

type fzKeys struct {
	service.ServiceKeyService
	calls *fzCalls
}

func (k fzKeys) VerifyServiceKey(context.Context, string, string) (*model.ServiceKey, error) {
	k.calls.seen = append(k.calls.seen, fzServiceKey)
	return nil, bcode.ErrServiceKeyInvalid
}

type fzIntegrations struct {
	service.TokenIntegrationService
	calls *fzCalls
}

func (i fzIntegrations) SignIn(context.Context, string) (*service.TokenSignIn, error) {
	i.calls.seen = append(i.calls.seen, fzProvider)
	return nil, bcode.ErrTokenUntrusted
}

type fzSessions struct {
	service.AuthenticationService
	calls *fzCalls
}

func (s fzSessions) ValidateToken(context.Context, string, string) (*model.CustomClaims, *model.User, error) {
	s.calls.seen = append(s.calls.seen, fzSessionJWT)
	return nil, nil, bcode.ErrTokenExpired
}

// fzUseVerifiers installs the recording checks for the length of tb.
func fzUseVerifiers(tb testing.TB) *fzCalls {
	tb.Helper()
	calls := &fzCalls{}
	oldKeys, oldUsers, oldTrust, oldIntegrations, oldSessions, oldCheck := serviceKeys, actingUsers, portalTrust, tokenIntegrations, sessions, sessionCheck
	tb.Cleanup(func() {
		serviceKeys, actingUsers, portalTrust, tokenIntegrations, sessions, sessionCheck = oldKeys, oldUsers, oldTrust, oldIntegrations, oldSessions, oldCheck
	})
	var users service.UserService = struct{ service.UserService }{}
	var trust service.PortalTrustService = struct{ service.PortalTrustService }{}
	UseServiceKeys(fzKeys{calls: calls}, users, trust)
	UseTokenIntegrations(fzIntegrations{calls: calls})
	sessions, sessionCheck = fzSessions{calls: calls}, nil
	return calls
}

// fzJWT is an unsigned JWT-shaped token with claims.
func fzJWT(claims string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"RS256"}`)) + "." + enc([]byte(claims)) + ".c2ln"
}

// fzExpected is which check a header's token belongs to, worked out from the
// token's shape: a service key by its prefix, a provider's token by an
// issuer other than VelaUX's, and anything else as a session.
func fzExpected(header string) fzVerifier {
	parts := strings.Split(header, " ")
	if header == "" || len(parts) != 2 || parts[1] == "" {
		return fzNone
	}
	token := parts[1]
	switch {
	case strings.HasPrefix(token, "vsk_"):
		return fzServiceKey
	case strings.HasPrefix(token, "vsc_"):
		return fzNone
	}
	if segs := strings.Split(token, "."); len(segs) == 3 {
		if body, err := base64.RawURLEncoding.DecodeString(segs[1]); err == nil {
			var c struct {
				Iss string `json:"iss"`
			}
			if json.Unmarshal(body, &c) == nil && c.Iss != "" && c.Iss != "vela-issuer" {
				return fzProvider
			}
		}
	}
	return fzSessionJWT
}

// FuzzAuthenticateClassifies checks every Authorization header goes to at
// most one check, the one its token's shape names, and that a token every
// check refuses never authenticates.
func FuzzAuthenticateClassifies(f *testing.F) {
	for _, h := range []string{
		"", "Bearer", "Bearer ", "Bearer  x", "Bearer a b",
		"Bearer vsk_0123456789abcdef_secret", "Bearer vsc_0123456789abcdef_secret",
		"Bearer VSK_0123456789abcdef_secret", "Bearer vsk", "Bearer vsk_", "bearer vsk_x_y", "Basic vsk_x_y",
		"Bearer " + fzJWT(`{"iss":"vela-issuer","sub":"admin"}`),
		"Bearer " + fzJWT(`{"iss":"https://token.actions.githubusercontent.com","sub":"repo:kubevela/velaux"}`),
		"Bearer " + fzJWT(`{"ISS":"https://okta.example.com"}`),
		"Bearer " + fzJWT(`{"iss":""}`),
		"Bearer " + fzJWT(`{"iss":7}`),
		"Bearer " + fzJWT(`{"iss":"vsk_"}`),
		"Bearer vsk_." + base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"x"}`)) + ".x",
		"Bearer a.b.c", "Bearer ..", "Bearer \x00",
	} {
		f.Add(h)
	}
	f.Fuzz(func(t *testing.T, header string) {
		calls := fzUseVerifiers(t)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
		if header != "" {
			req.Header["Authorization"] = []string{header}
		}
		res := httptest.NewRecorder()
		ok := authenticate(req, res)
		assert.False(t, ok, "header %q authenticated though every check refuses", header)
		assert.GreaterOrEqual(t, res.Code, 400)
		got := fzNone
		switch len(calls.seen) {
		case 0:
		case 1:
			got = calls.seen[0]
		default:
			got = fzMoreThanOne
		}
		require.Equal(t, fzExpected(header), got, "header %q", header)
	})
}
