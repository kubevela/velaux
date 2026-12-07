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
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/form3tech-oss/jwt-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	jose "gopkg.in/go-jose/go-jose.v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// gapDexIdP is a Dex that answers any authorization code with an ID token
// carrying claims, for audience aud.
type gapDexIdP struct {
	*httptest.Server
	key    *rsa.PrivateKey
	mu     sync.Mutex
	claims map[string]interface{}
	aud    string
}

func newGapDexIdP(t *testing.T) *gapDexIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	idp := &gapDexIdP{key: key, aud: "velaux"}
	idp.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"issuer": idp.URL, "jwks_uri": idp.URL + "/keys",
				"authorization_endpoint": idp.URL + "/auth", "token_endpoint": idp.URL + "/token",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/keys":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &idp.key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
		case "/token":
			if r.PostFormValue("code") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token": "at", "token_type": "bearer", "refresh_token": "rt", "id_token": idp.idToken(t),
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(idp.Close)
	return idp
}

func (idp *gapDexIdP) idToken(t *testing.T) string {
	idp.mu.Lock()
	claims := map[string]interface{}{"iss": idp.URL, "aud": idp.aud, "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
	for k, v := range idp.claims {
		claims[k] = v
	}
	idp.mu.Unlock()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: idp.key, KeyID: "k1"}}, nil)
	require.NoError(t, err)
	body, err := json.Marshal(claims)
	require.NoError(t, err)
	jws, err := signer.Sign(body)
	require.NoError(t, err)
	s, err := jws.CompactSerialize()
	require.NoError(t, err)
	return s
}

// signingInAs makes the next code answer with claims for sub at connector.
func (idp *gapDexIdP) signingInAs(email, sub, connector string, groups ...string) {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	idp.claims = map[string]interface{}{"email": email, "email_verified": true, "sub": dexSubject(sub, connector), "groups": groups}
}

// gapKeptLogins records each sign-in kept for reading hubs, failing with err.
type gapKeptLogins struct {
	PortalIdentityService
	kept []string
	err  error
}

func (k *gapKeptLogins) KeepLogin(_ context.Context, user string, token *oauth2.Token) error {
	k.kept = append(k.kept, user+" "+token.RefreshToken)
	return k.err
}

// gapDexSignIns is s in Dex mode, its Dex config naming idp.
func gapDexSignIns(t *testing.T, idp *gapDexIdP) *signIns {
	t.Helper()
	s := newSignIns(t)
	s.inDexMode(t)
	cfg, err := yaml.Marshal(model.DexConfig{Issuer: idp.URL, StaticClients: []model.DexStaticClient{{ID: "velaux", Secret: "s", RedirectURIs: []string{"http://velaux/callback"}}}})
	require.NoError(t, err)
	require.NoError(t, s.cli.Create(context.Background(), &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: DexConfigSecret},
		Data:       map[string][]byte{secretDexConfigKey: cfg},
	}))
	s.auth.GroupMappingService = &groupMappingServiceImpl{Store: s.store, KubeClient: s.cli}
	return s
}

// gapSignedToken is a VelaUX token for claims, signed with key.
func gapSignedToken(t *testing.T, claims model.CustomClaims, method jwt.SigningMethod, key interface{}) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	require.NoError(t, err)
	return s
}

func gapClaims(user, grant string, from, to time.Time) model.CustomClaims {
	return model.CustomClaims{
		StandardClaims: jwt.StandardClaims{IssuedAt: from.Unix(), NotBefore: from.Unix(), ExpiresAt: to.Unix(), Issuer: jwtIssuer},
		Username:       user, GrantType: grant,
	}
}

func TestAnIdPSignInIsKeptForReadingHubs(t *testing.T) {
	ctx := context.Background()
	idp := newGapDexIdP(t)
	s := gapDexSignIns(t, idp)
	keep := &gapKeptLogins{}
	s.auth.PortalIdentityService = keep
	idp.signingInAs("fionnuala@example.com", "fionnuala", "okta")

	res, err := s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
	require.NoError(t, err)
	assert.NotEmpty(t, res.AccessToken)
	assert.Equal(t, []string{res.User.Name + " rt"}, keep.kept)
	claims, err := ParseToken(res.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, model.SignInSSO, claims.Via)

	keep.err = errors.New("the store is full")
	_, err = s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
	assert.NoError(t, err, "a sign-in not kept for hubs still signs in to this one")
}

func TestADisabledIdPUserIsRefusedAtSignIn(t *testing.T) {
	ctx := context.Background()
	idp := newGapDexIdP(t)
	s := gapDexSignIns(t, idp)
	require.NoError(t, s.store.Add(ctx, &model.User{Name: "sadhbh", Email: "sadhbh@example.com", Disabled: true}))
	keep := &gapKeptLogins{}
	s.auth.PortalIdentityService = keep
	idp.signingInAs("sadhbh@example.com", "sadhbh", "okta")

	res, err := s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
	assert.Equal(t, bcode.ErrUserDisabled, err)
	assert.Nil(t, res)
	assert.Empty(t, keep.kept, "no sign-in is kept for a disabled user")
}

func TestADexPasswordSignInIsRefusedWhileSSOIsTheOnlyWayIn(t *testing.T) {
	ctx := context.Background()
	idp := newGapDexIdP(t)
	s := gapDexSignIns(t, idp)
	info, err := s.sys.Get(ctx)
	require.NoError(t, err)
	info.SSOOnly = true
	require.NoError(t, s.store.Put(ctx, info))

	idp.signingInAs("fionnuala@example.com", "fionnuala", dexPasswordConnector)
	_, err = s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
	assert.Equal(t, bcode.ErrPasswordSignInOff, err, "Dex's own password database is a password sign-in")

	idp.signingInAs("fionnuala@example.com", "fionnuala", "okta")
	_, err = s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
	assert.NoError(t, err)
}

func TestAnIDTokenForAnotherClientIsRefused(t *testing.T) {
	ctx := context.Background()
	idp := newGapDexIdP(t)
	s := gapDexSignIns(t, idp)
	idp.aud = "someone-else"
	idp.signingInAs("fionnuala@example.com", "fionnuala", "okta")

	_, err := s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
	assert.ErrorContains(t, err, "audience")
	users, err := s.store.List(ctx, &model.User{}, nil)
	require.NoError(t, err)
	assert.Empty(t, users, "no user is made from a token meant for someone else")
}

func TestADexSignInNeedsACodeTheIdPAccepts(t *testing.T) {
	ctx := context.Background()
	idp := newGapDexIdP(t)
	s := gapDexSignIns(t, idp)

	_, err := s.auth.Login(ctx, apisv1.LoginRequest{Username: "admin", Password: "password1"})
	assert.Equal(t, bcode.ErrInvalidLoginRequest, err, "in Dex mode a password goes to Dex, not here")

	idp.Close()
	_, err = s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
	assert.Error(t, err, "an IdP that cannot be reached signs no one in")
}

func TestAnUnknownLoginTypeSignsNoOneIn(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "gormlaith", model.SignInPassword)
	info, err := s.sys.Get(ctx)
	require.NoError(t, err)
	info.LoginType = "ldap"
	require.NoError(t, s.store.Put(ctx, info))

	_, err = s.auth.Login(ctx, apisv1.LoginRequest{Username: "gormlaith", Password: "password1"})
	assert.Equal(t, bcode.ErrUnsupportedLoginType, err)
}

func TestAPasswordSignInRefusesWhoeverCannotSignIn(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "gormlaith", model.SignInPassword)
	hash, err := GeneratePasswordHash("password1")
	require.NoError(t, err)
	require.NoError(t, s.store.Add(ctx, &model.User{Name: "ci", Service: true, Password: hash}))
	require.NoError(t, s.store.Add(ctx, &model.User{Name: "sadhbh", Password: hash, Disabled: true}))

	for _, c := range []struct {
		why      string
		req      apisv1.LoginRequest
		expected error
	}{
		{"no password", apisv1.LoginRequest{Username: "gormlaith"}, bcode.ErrInvalidLoginRequest},
		{"no user name", apisv1.LoginRequest{Password: "password1"}, bcode.ErrInvalidLoginRequest},
		{"no such user", apisv1.LoginRequest{Username: "nobody", Password: "password1"}, bcode.ErrUsernameNotExist},
		{"a service account", apisv1.LoginRequest{Username: "ci", Password: "password1"}, bcode.ErrServiceAccountSignIn},
		{"a disabled user", apisv1.LoginRequest{Username: "sadhbh", Password: "password1"}, bcode.ErrUserDisabled},
	} {
		res, err := s.auth.Login(ctx, c.req)
		assert.Equal(t, c.expected, err, c.why)
		assert.Nil(t, res, c.why)
	}
	_, err = s.auth.Login(ctx, apisv1.LoginRequest{Username: "gormlaith", Password: "password2"})
	assert.Error(t, err, "a wrong password")
}

func TestOnlyATokenVelaUXSignedIsAccepted(t *testing.T) {
	now := time.Now()
	good := gapClaims("gormlaith", GrantTypeAccess, now.Add(-time.Minute), now.Add(time.Hour))

	_, err := ParseToken(gapSignedToken(t, good, jwt.SigningMethodHS256, []byte(signedKey+"-not")))
	assert.Equal(t, bcode.ErrTokenInvalid, err, "signed with another key")

	_, err = ParseToken(gapSignedToken(t, good, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType))
	assert.Equal(t, bcode.ErrTokenInvalid, err, "not signed at all")

	_, err = ParseToken("not.a.token")
	assert.Equal(t, bcode.ErrTokenMalformed, err)
	_, err = ParseToken("")
	assert.Equal(t, bcode.ErrTokenMalformed, err)

	_, err = ParseToken(gapSignedToken(t, gapClaims("gormlaith", GrantTypeAccess, now.Add(-2*time.Hour), now.Add(-time.Hour)), jwt.SigningMethodHS256, []byte(signedKey)))
	assert.Equal(t, bcode.ErrTokenExpired, err)

	early := gapClaims("gormlaith", GrantTypeAccess, now.Add(time.Hour), now.Add(2*time.Hour))
	early.IssuedAt = now.Unix()
	_, err = ParseToken(gapSignedToken(t, early, jwt.SigningMethodHS256, []byte(signedKey)))
	assert.Equal(t, bcode.ErrTokenNotValidYet, err)

	claims, err := ParseToken(gapSignedToken(t, good, jwt.SigningMethodHS256, []byte(signedKey)))
	require.NoError(t, err)
	assert.Equal(t, "gormlaith", claims.Username)
}

func TestATokenIsAcceptedOnlyForItsOwnGrantAndALiveSession(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "gormlaith", model.SignInPassword)
	res, err := s.auth.Login(ctx, apisv1.LoginRequest{Username: "gormlaith", Password: "password1"})
	require.NoError(t, err)

	_, _, err = s.auth.ValidateToken(ctx, res.RefreshToken, GrantTypeAccess)
	assert.Equal(t, bcode.ErrNotAccessToken, err, "a refresh token is not an access token")
	_, _, err = s.auth.ValidateToken(ctx, res.AccessToken, GrantTypeRefresh)
	assert.Equal(t, bcode.ErrTokenInvalid, err, "nor the other way round")
	_, err = s.auth.RefreshToken(ctx, res.AccessToken)
	assert.Equal(t, bcode.ErrTokenInvalid, err)

	_, user, err := s.auth.ValidateToken(ctx, res.AccessToken, GrantTypeAccess)
	require.NoError(t, err)
	assert.Equal(t, "gormlaith", user.Name)

	require.NoError(t, s.auth.Logout(ctx, "gormlaith"))
	_, _, err = s.auth.ValidateToken(ctx, res.AccessToken, GrantTypeAccess)
	assert.Equal(t, bcode.ErrSessionEnded, err, "signing out ends every token issued before")
	_, err = s.auth.RefreshToken(ctx, res.RefreshToken)
	assert.Equal(t, bcode.ErrSessionEnded, err)

	res, err = s.auth.Login(ctx, apisv1.LoginRequest{Username: "gormlaith", Password: "password1"})
	require.NoError(t, err)
	u, err := s.users.GetUser(ctx, "gormlaith")
	require.NoError(t, err)
	u.Disabled = true
	require.NoError(t, s.store.Put(ctx, u))
	_, _, err = s.auth.ValidateToken(ctx, res.AccessToken, GrantTypeAccess)
	assert.Equal(t, bcode.ErrUserDisabled, err, "a user disabled while signed in is told so")
	_, err = s.auth.RefreshToken(ctx, res.RefreshToken)
	assert.Equal(t, bcode.ErrUserDisabled, err)

	require.NoError(t, s.store.Delete(ctx, u))
	_, _, err = s.auth.ValidateToken(ctx, res.AccessToken, GrantTypeAccess)
	assert.Equal(t, bcode.ErrSessionEnded, err, "a deleted user's tokens end with them")
	assert.Error(t, s.auth.Logout(ctx, "gormlaith"), "no one to sign out")
}

func TestAnExpiredRefreshTokenIsReportedAsSuch(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "gormlaith", model.SignInPassword)
	now := time.Now()
	stale := gapSignedToken(t, gapClaims("gormlaith", GrantTypeRefresh, now.Add(-48*time.Hour), now.Add(-24*time.Hour)), jwt.SigningMethodHS256, []byte(signedKey))

	_, err := s.auth.RefreshToken(ctx, stale)
	assert.Equal(t, bcode.ErrRefreshTokenExpired, err)
}

func TestAMalformedDexConfigIsRefused(t *testing.T) {
	ctx := context.Background()
	noClients, err := yaml.Marshal(model.DexConfig{Issuer: "http://velaux/dex"})
	require.NoError(t, err)
	noRedirect, err := yaml.Marshal(model.DexConfig{Issuer: "http://velaux/dex", StaticClients: []model.DexStaticClient{{ID: "velaux"}}})
	require.NoError(t, err)
	for why, data := range map[string]map[string][]byte{
		"no data":        nil,
		"not YAML":       {secretDexConfigKey: []byte("issuer: [")},
		"no client":      {secretDexConfigKey: noClients},
		"no redirect":    {secretDexConfigKey: noRedirect},
		"the wrong type": {secretDexConfigKey: []byte("staticClients: a string")},
	} {
		t.Run(why, func(t *testing.T) {
			s := newSignIns(t)
			require.NoError(t, s.cli.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: DexConfigSecret}, Data: data}))
			_, err := s.auth.GetDexConfig(ctx)
			assert.Equal(t, bcode.ErrInvalidDexConfig, err)
			s.inDexMode(t)
			_, err = s.auth.Login(ctx, apisv1.LoginRequest{Code: "c0de"})
			assert.Equal(t, bcode.ErrInvalidDexConfig, err)
		})
	}
}

func TestTheLoginTypeIsLocalUntilDexIsChosen(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	res, err := s.auth.GetLoginType(ctx)
	require.NoError(t, err)
	assert.Equal(t, model.LoginTypeLocal, res.LoginType)

	s.inDexMode(t)
	res, err = s.auth.GetLoginType(ctx)
	require.NoError(t, err)
	assert.Equal(t, model.LoginTypeDex, res.LoginType)
}

func TestAMalformedPlatformRoleMappingLeavesAUsersRolesAlone(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withGroupMapping(t, adminGroup)
	u := s.ssoSignIn(t, "platform-admins")
	require.Equal(t, []string{AdminRole}, u.UserRoles)

	cm := &corev1.ConfigMap{}
	require.NoError(t, s.cli.Get(ctx, gapRBACKey(), cm))
	cm.Data = map[string]string{GroupPlatformRolesConfigMapKey: "platform-admins: [admin", GroupMappingConfigMapKey: "groups: [x"}
	require.NoError(t, s.cli.Update(ctx, cm))

	u = s.ssoSignIn(t)
	assert.Equal(t, []string{AdminRole}, u.UserRoles, "a mapping that cannot be read neither grants nor takes roles")
	assert.Equal(t, []string{AdminRole}, u.GroupPlatformRoles)
}
