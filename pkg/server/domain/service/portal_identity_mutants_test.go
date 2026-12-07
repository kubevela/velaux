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
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	velatypes "github.com/oam-dev/kubevela/apis/types"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

var errMutKube = errors.New("the cluster is unreachable")

// mutIdentities is a portal's identity service on a cluster whose calls go through funcs.
func mutIdentities(t *testing.T, funcs interceptor.Funcs) *portalIdentityServiceImpl {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithInterceptorFuncs(funcs).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "velaux-portal"}, fake.NewClientBuilder().WithScheme(common2.Scheme).Build())
	require.NoError(t, err)
	return &portalIdentityServiceImpl{Store: store, KubeClient: cli, Namespace: "velaux-portal", keep: true}
}

// mutFailGetOf fails each read of the Secret called name.
func mutFailGetOf(name string) interceptor.Funcs {
	return interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
		if key.Name == name {
			return errMutKube
		}
		return c.Get(ctx, key, obj, opts...)
	}}
}

// mutJWT is an unsigned token with claims as its body.
func mutJWT(t *testing.T, claims map[string]interface{}) string {
	t.Helper()
	body, err := json.Marshal(claims)
	require.NoError(t, err)
	return "e30." + base64.RawURLEncoding.EncodeToString(body) + ".sig"
}

func TestATokenIsFreshOnlyWhileMostOfItsLifeIsLeft(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	at := func(d time.Duration) int64 { return now.Add(d).Unix() }
	for name, c := range map[string]struct {
		token string
		fresh bool
	}{
		"two parts":                       {"e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1900000000}`)), false},
		"one part":                        {"token", false},
		"a body not base64":               {"e30.!!!.sig", false},
		"a body not JSON":                 {"e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1900000000,"iat":"soon"}`)) + ".sig", false},
		"no end":                          {mutJWT(t, map[string]interface{}{"iat": at(-time.Minute)}), false},
		"no start, an hour left":          {mutJWT(t, map[string]interface{}{"exp": at(time.Hour)}), true},
		"no start, a minute left":         {mutJWT(t, map[string]interface{}{"exp": at(time.Minute)}), false},
		"no start, a minute and a second": {mutJWT(t, map[string]interface{}{"exp": at(time.Minute + time.Second)}), true},
		"starting as it ends, soon":       {mutJWT(t, map[string]interface{}{"iat": at(30 * time.Second), "exp": at(30 * time.Second)}), false},
		"starting after it ends":          {mutJWT(t, map[string]interface{}{"iat": at(2 * time.Hour), "exp": at(30 * time.Second)}), false},
		"a fifth through its life":        {mutJWT(t, map[string]interface{}{"iat": at(-time.Hour), "exp": at(4 * time.Hour)}), true},
		"most of the way through":         {mutJWT(t, map[string]interface{}{"iat": at(-4 * time.Hour), "exp": at(time.Hour)}), false},
	} {
		assert.Equal(t, c.fresh, tokenFresh(c.token, now), name)
	}
}

func TestOnlyAWellFormedIDTokenNamesGroups(t *testing.T) {
	assert.Nil(t, unverifiedGroups("token"))
	assert.Nil(t, unverifiedGroups("e30."+base64.RawURLEncoding.EncodeToString([]byte(`{"groups":["eu-access"]}`))), "two parts")
	assert.Nil(t, unverifiedGroups("e30."+base64.RawURLEncoding.EncodeToString([]byte(`{"groups":["eu-access"],"email":5}`))+".sig"), "a body that is not the claims")
	assert.Equal(t, []string{"eu-access"}, unverifiedGroups(mutJWT(t, map[string]interface{}{"groups": []string{"eu-access"}})))
}

func TestAPortalKeepsASignInWithEitherToken(t *testing.T) {
	ctx := context.Background()
	kept := func(svc *portalIdentityServiceImpl, user string) bool {
		var s corev1.Secret
		err := svc.KubeClient.Get(ctx, client.ObjectKey{Namespace: "velaux-portal", Name: loginSecretName(user)}, &s)
		return err == nil
	}
	svc, _, _ := identities(t, nil)
	require.NoError(t, svc.KeepLogin(ctx, "both", (&oauth2.Token{RefreshToken: "r"}).WithExtra(map[string]interface{}{"id_token": "i"})))
	require.NoError(t, svc.KeepLogin(ctx, "refresh", &oauth2.Token{RefreshToken: "r"}))
	require.NoError(t, svc.KeepLogin(ctx, "id", (&oauth2.Token{}).WithExtra(map[string]interface{}{"id_token": "i"})))
	require.NoError(t, svc.KeepLogin(ctx, "neither", &oauth2.Token{AccessToken: "at"}))
	assert.True(t, kept(svc, "both"))
	assert.True(t, kept(svc, "refresh"))
	assert.True(t, kept(svc, "id"))
	assert.False(t, kept(svc, "neither"), "nothing to prove them with")

	svc.keep = false
	require.NoError(t, svc.KeepLogin(ctx, "hub-user", &oauth2.Token{RefreshToken: "r"}))
	assert.False(t, kept(svc, "hub-user"), "a hub keeps no sign-ins")
}

func TestSigningInAgainReplacesTheTokenSentToHubs(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _, _ := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	first := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "n": 1})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{RefreshToken: "refresh-0"}).WithExtra(map[string]interface{}{"id_token": first})))
	tok, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	require.Equal(t, first, tok)

	second := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "n": 2})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{RefreshToken: "refresh-0"}).WithExtra(map[string]interface{}{"id_token": second})))
	tok, err = svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.Equal(t, second, tok)
}

func TestForgettingASignInFailsWhenTheSecretCannotBeDeleted(t *testing.T) {
	svc := mutIdentities(t, interceptor.Funcs{Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error {
		return errMutKube
	}})
	assert.ErrorIs(t, svc.ForgetLogin(context.Background(), "fionnuala"), errMutKube, "a refresh token left behind is not forgotten")
}

func TestKeepingASignInFailsWhenTheSecretCannotBeRead(t *testing.T) {
	svc := mutIdentities(t, mutFailGetOf(loginSecretName("fionnuala")))
	err := svc.KeepLogin(context.Background(), "fionnuala", &oauth2.Token{RefreshToken: "r"})
	assert.ErrorIs(t, err, errMutKube)
}

func TestNoIdentityIsSentWhenThePortalCannotProveIt(t *testing.T) {
	ctx := context.Background()
	svc := mutIdentities(t, mutFailGetOf(portalSigningSecret))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "admin", Email: "admin@example.com"}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))

	tok, err := svc.IdentityFor(ctx, "admin", "key1")
	assert.ErrorIs(t, err, errMutKube, "a local user")
	assert.Empty(t, tok)
	tok, err = svc.IdentityFor(WithJobToken(ctx, "job"), "ci-bot", "key1")
	assert.ErrorIs(t, err, errMutKube, "a CI job")
	assert.Empty(t, tok)
	tok, err = svc.LimitFor(ctx, []string{"applications-read"}, nil, "key1")
	assert.ErrorIs(t, err, errMutKube, "a key's limit")
	assert.Empty(t, tok)
	pub, err := svc.PublicKey(ctx)
	assert.ErrorIs(t, err, errMutKube, "the public key")
	assert.Empty(t, pub)

	svc.Store = mutFaulty(svc.Store, "Get", &model.User{})
	tok, err = svc.IdentityFor(ctx, "admin", "key1")
	assert.ErrorIs(t, err, errMutFaulty, "a user who cannot be read")
	assert.Empty(t, tok)
}

func TestAUserWhoCannotBeReadIsNotFreeOfGroups(t *testing.T) {
	svc, _, _ := identities(t, nil)
	svc.Store = mutFaulty(svc.Store, "Get", &model.User{})
	_, _, err := svc.GroupsOf(context.Background(), "fionnuala")
	assert.ErrorIs(t, err, errMutFaulty)
}

func TestAnEndedSignInIsNotJudgedByItsGroups(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := identities(t, newIdP(t))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	groups, held, err := svc.GroupsOf(ctx, "fionnuala")
	require.NoError(t, err)
	assert.Nil(t, groups)
	assert.False(t, held, "nothing kept: the call fails on the sign-in instead")
}

func TestAPortalSignedIdentityIsReusedAsTheClockMoves(t *testing.T) {
	ctx := context.Background()
	svc, _, advance := identities(t, nil)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "admin", Email: "admin@example.com"}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))
	user, err := svc.IdentityFor(ctx, "admin", "key1")
	require.NoError(t, err)
	bot, err := svc.IdentityFor(ctx, "ci-bot", "key1")
	require.NoError(t, err)
	advance(time.Minute)
	again, err := svc.IdentityFor(ctx, "admin", "key1")
	require.NoError(t, err)
	assert.Equal(t, user, again)
	again, err = svc.IdentityFor(ctx, "ci-bot", "key1")
	require.NoError(t, err)
	assert.Equal(t, bot, again)
}

// mutTokenServer answers each refresh with reply.
func mutTokenServer(t *testing.T, reply map[string]interface{}) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reply)
	}))
	t.Cleanup(s.Close)
	return s
}

func mutRenewing(t *testing.T, s *httptest.Server, funcs interceptor.Funcs) *portalIdentityServiceImpl {
	t.Helper()
	svc := mutIdentities(t, funcs)
	svc.oauth = func(context.Context) (*oauth2.Config, error) {
		return &oauth2.Config{ClientID: "velaux-portal", Endpoint: oauth2.Endpoint{TokenURL: s.URL}}, nil
	}
	require.NoError(t, svc.Store.Add(context.Background(), &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	require.NoError(t, svc.saveLogin(context.Background(), "fionnuala", "refresh-0", ""))
	return svc
}

func TestAProviderReplyWithNoIDTokenSendsNoIdentity(t *testing.T) {
	s := mutTokenServer(t, map[string]interface{}{"access_token": "at", "token_type": "bearer", "refresh_token": "refresh-1"})
	svc := mutRenewing(t, s, interceptor.Funcs{})
	tok, err := svc.IdentityFor(context.Background(), "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err)
	assert.Empty(t, tok)
}

func TestARenewalKeepsTheRefreshTokenWhenTheProviderSendsNoNewOne(t *testing.T) {
	ctx := context.Background()
	idTok := mutJWT(t, map[string]interface{}{"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()})
	s := mutTokenServer(t, map[string]interface{}{"access_token": "at", "token_type": "bearer", "id_token": idTok})
	svc := mutRenewing(t, s, interceptor.Funcs{})
	tok, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.Equal(t, idTok, tok)
	var secret corev1.Secret
	require.NoError(t, svc.KubeClient.Get(ctx, client.ObjectKey{Namespace: "velaux-portal", Name: loginSecretName("fionnuala")}, &secret))
	assert.Equal(t, "refresh-0", string(secret.Data["refreshToken"]))
	assert.Equal(t, idTok, string(secret.Data["idToken"]))
}

func TestARenewalKeepsTheProvidersNewRefreshToken(t *testing.T) {
	ctx := context.Background()
	idTok := mutJWT(t, map[string]interface{}{"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()})
	s := mutTokenServer(t, map[string]interface{}{"access_token": "at", "token_type": "bearer", "id_token": idTok, "refresh_token": "refresh-1"})
	svc := mutRenewing(t, s, interceptor.Funcs{})
	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	var secret corev1.Secret
	require.NoError(t, svc.KubeClient.Get(ctx, client.ObjectKey{Namespace: "velaux-portal", Name: loginSecretName("fionnuala")}, &secret))
	assert.Equal(t, "refresh-1", string(secret.Data["refreshToken"]), "the provider takes each refresh token once")
}

func TestARenewalThatCannotBeKeptIsNotSent(t *testing.T) {
	idTok := mutJWT(t, map[string]interface{}{"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()})
	s := mutTokenServer(t, map[string]interface{}{"access_token": "at", "token_type": "bearer", "id_token": idTok, "refresh_token": "refresh-1"})
	svc := mutRenewing(t, s, interceptor.Funcs{Update: func(context.Context, client.WithWatch, client.Object, ...client.UpdateOption) error {
		return errMutKube
	}})
	tok, err := svc.IdentityFor(context.Background(), "fionnuala", "key1")
	assert.ErrorIs(t, err, errMutKube, "the provider took the old refresh token; the new one must be kept to sign in again")
	assert.Empty(t, tok)
}

func TestThePortalRenewsWithTheLoginProviderItIsConfiguredWith(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	dex := func(data map[string][]byte) *portalIdentityServiceImpl {
		cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
		require.NoError(t, cli.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: DexConfigSecret, Namespace: velatypes.DefaultKubeVelaNS}, Data: data}))
		return &portalIdentityServiceImpl{KubeClient: cli}
	}
	config := func(issuer string) map[string][]byte {
		return map[string][]byte{secretDexConfigKey: []byte("issuer: " + issuer + "\nstaticClients:\n- id: velaux\n  secret: s3cret\n  redirectURIs: [\"https://velaux.example.com/callback\"]\n")}
	}

	conf, err := dex(config(idp.URL)).oauthConfig(ctx)
	require.NoError(t, err)
	require.NotNil(t, conf)
	assert.Equal(t, "velaux", conf.ClientID)
	assert.Equal(t, "s3cret", conf.ClientSecret)
	assert.Equal(t, idp.URL+"/token", conf.Endpoint.TokenURL)

	conf, err = dex(nil).oauthConfig(ctx)
	assert.Equal(t, bcode.ErrInvalidDexConfig, err, "a dex config with nothing in it")
	assert.Nil(t, conf)

	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	conf, err = dex(config(down.URL)).oauthConfig(ctx)
	assert.Error(t, err, "a provider that cannot be reached")
	assert.Nil(t, conf)
}
