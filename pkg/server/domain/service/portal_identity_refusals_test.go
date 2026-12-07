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
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// gapUnsignedJWT is a token with body as its claims and no real signature.
func gapUnsignedJWT(t *testing.T, body map[string]interface{}) string {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	return "e30." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"
}

// gapIdentities is identities over a cluster with funcs intercepting its calls.
func gapIdentities(t *testing.T, funcs interceptor.Funcs) *portalIdentityServiceImpl {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithInterceptorFuncs(funcs).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "velaux-portal"}, cli)
	require.NoError(t, err)
	return &portalIdentityServiceImpl{Store: store, KubeClient: cli, Namespace: "velaux-portal", keep: true}
}

// gapFailSecrets fails every call on a Secret named name.
func gapFailSecrets(name string) interceptor.Funcs {
	isIt := func(obj client.Object) bool {
		_, ok := obj.(*corev1.Secret)
		return ok && obj.GetName() == name
	}
	return interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*corev1.Secret); ok && key.Name == name {
				return errGapKube
			}
			return c.Get(ctx, key, obj, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if isIt(obj) {
				return errGapKube
			}
			return c.Delete(ctx, obj, opts...)
		},
	}
}

func TestAnUnknownUserHasNoIdentityToSend(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := identities(t, nil)
	_, err := svc.IdentityFor(ctx, "ghost", "key1")
	assert.ErrorIs(t, err, datastore.ErrRecordNotExist)
	_, _, err = svc.GroupsOf(ctx, "ghost")
	assert.ErrorIs(t, err, datastore.ErrRecordNotExist)
}

func TestAnSSOUserWhoseSignInWasNotKeptMustSignInAgain(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := identities(t, nil)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))

	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err, "never one the portal signs in their place")

	groups, held, err := svc.GroupsOf(ctx, "fionnuala")
	require.NoError(t, err, "an ended sign-in is refused where the call is made, not here")
	assert.Empty(t, groups)
	assert.False(t, held)
}

func TestAKeptSignInWithNoRefreshTokenEndsWithItsIDToken(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _, advance := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	id := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "groups": []string{"dev"}})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{AccessToken: "at"}).WithExtra(map[string]interface{}{"id_token": id})))

	tok, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.Equal(t, id, tok)
	groups, held, err := svc.GroupsOf(ctx, "fionnuala")
	require.NoError(t, err)
	assert.True(t, held)
	assert.Equal(t, []string{"dev"}, groups)

	advance(2 * time.Hour)
	_, err = svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err)
	assert.Zero(t, idp.refreshes, "nothing to renew it with")
}

func TestARefreshTheProviderRefusesEndsTheSignIn(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _, advance := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	id := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com"})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{RefreshToken: "claimed-elsewhere"}).WithExtra(map[string]interface{}{"id_token": id})))
	advance(2 * time.Hour)

	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err)
}

func TestARenewalWithNoIDTokenEndsTheSignIn(t *testing.T) {
	ctx := context.Background()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"access_token": "at", "token_type": "bearer", "refresh_token": "next"})
	}))
	t.Cleanup(provider.Close)
	svc, _, _ := identities(t, nil)
	svc.oauth = func(context.Context) (*oauth2.Config, error) {
		return &oauth2.Config{ClientID: "velaux-portal", Endpoint: oauth2.Endpoint{TokenURL: provider.URL + "/token"}}, nil
	}
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", &oauth2.Token{RefreshToken: "refresh-0"}))

	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err, "an access token alone proves no one to a hub")
}

func TestASignInIsNotRenewedWithoutTheDexConfig(t *testing.T) {
	ctx := context.Background()
	svc, cli, _ := identities(t, nil)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", &oauth2.Token{RefreshToken: "refresh-0"}))
	require.NoError(t, cli.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: DexConfigSecret}}))

	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrInvalidDexConfig, err)
}

func TestOnlyAPortalKeepsSignIns(t *testing.T) {
	ctx := context.Background()
	svc, cli, _ := identities(t, nil)
	svc.keep = false
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", &oauth2.Token{RefreshToken: "refresh-0"}))
	require.NoError(t, svc.ForgetLogin(ctx, "fionnuala"))

	svc.keep = true
	require.NoError(t, svc.KeepLogin(ctx, "cathal", &oauth2.Token{AccessToken: "at"}), "nothing to keep")

	secrets := &corev1.SecretList{}
	require.NoError(t, cli.List(ctx, secrets))
	assert.Empty(t, secrets.Items, "no provider tokens are kept on a hub, nor empty ones on a portal")
}

func TestForgettingASignInEndsItAtOnce(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _, _ := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	id := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com"})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{RefreshToken: "refresh-0"}).WithExtra(map[string]interface{}{"id_token": id})))
	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)

	require.NoError(t, svc.ForgetLogin(ctx, "fionnuala"))
	_, err = svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err, "not even the copy held in memory is sent")
	assert.NoError(t, svc.ForgetLogin(ctx, "fionnuala"), "forgetting twice is fine")
}

func TestASignInTheClusterCannotStoreOrDropIsReported(t *testing.T) {
	ctx := context.Background()
	svc := gapIdentities(t, gapFailSecrets(loginSecretName("fionnuala")))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))

	assert.ErrorIs(t, svc.KeepLogin(ctx, "fionnuala", &oauth2.Token{RefreshToken: "refresh-0"}), errGapKube)
	assert.ErrorIs(t, svc.ForgetLogin(ctx, "fionnuala"), errGapKube)
	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.ErrorIs(t, err, errGapKube, "not mistaken for a sign-in that has ended")
}

func TestAPortalSigningKeyThatIsNotAnEd25519SeedIsNeverUsed(t *testing.T) {
	ctx := context.Background()
	svc, cli, _ := identities(t, nil)
	require.NoError(t, cli.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "velaux-portal", Name: portalSigningSecret},
		Data:       map[string][]byte{"seed": []byte("too short")},
	}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "admin", Email: "admin@example.com"}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "ci", Service: true}))

	_, err := svc.PublicKey(ctx)
	assert.ErrorContains(t, err, "no Ed25519 seed")
	_, err = svc.IdentityFor(ctx, "admin", "key1")
	assert.ErrorContains(t, err, "no Ed25519 seed")
	_, err = svc.IdentityFor(ctx, "ci", "key1")
	assert.ErrorContains(t, err, "no Ed25519 seed")
	_, err = svc.IdentityFor(WithJobToken(ctx, "job-token"), "ci", "key1")
	assert.ErrorContains(t, err, "no Ed25519 seed")
	_, err = svc.LimitFor(ctx, []string{"viewer"}, nil, "key1")
	assert.ErrorContains(t, err, "no Ed25519 seed")
}

func TestAPortalSigningKeyTheClusterCannotReadIsReported(t *testing.T) {
	ctx := context.Background()
	svc := gapIdentities(t, gapFailSecrets(portalSigningSecret))
	_, err := svc.PublicKey(ctx)
	assert.ErrorIs(t, err, errGapKube, "no new key is made in place of one that could not be read")
}

func TestReplicasMakingTheSigningKeyAtOnceShareOne(t *testing.T) {
	ctx := context.Background()
	theirs := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	raced := func(seed []byte) interceptor.Funcs {
		return interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if s, ok := obj.(*corev1.Secret); ok && s.Name == portalSigningSecret {
				first := s.DeepCopy()
				first.Data = map[string][]byte{"seed": seed}
				require.NoError(t, c.Create(ctx, first))
				return apierrors.NewAlreadyExists(schema.GroupResource{Resource: "secrets"}, s.Name)
			}
			return c.Create(ctx, obj, opts...)
		}}
	}

	svc := gapIdentities(t, raced(theirs.Seed()))
	pub, err := svc.PublicKey(ctx)
	require.NoError(t, err)
	assert.Equal(t, base64.StdEncoding.EncodeToString(theirs.Public().(ed25519.PublicKey)), pub, "the replica that made it first wins")

	svc = gapIdentities(t, raced([]byte("short")))
	_, err = svc.PublicKey(ctx)
	assert.ErrorContains(t, err, "no Ed25519 seed")
}

func TestALimitIsSignedForOneHubKeyAndIsNoIdentity(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := identities(t, nil)
	tok, err := svc.LimitFor(ctx, []string{"viewer"}, nil, "key1")
	require.NoError(t, err)
	pub, err := svc.PublicKey(ctx)
	require.NoError(t, err)

	c, err := verifyPortalLimit(pub, tok, "key1", time.Now())
	require.NoError(t, err)
	assert.Equal(t, []string{"viewer"}, c.Sets)
	_, err = verifyPortalLimit(pub, tok, "key2", time.Now())
	assert.Error(t, err, "made for another hub's key")
	_, err = verifyPortalIdentity(pub, tok, "key1", time.Now())
	assert.Error(t, err, "a limit names no one")
}

func TestATokenThatCannotBeReadIsNeverFresh(t *testing.T) {
	now := time.Now()
	for why, tok := range map[string]string{
		"not three parts":      "a.b",
		"not base64":           "e30.!!!.sig",
		"not JSON":             "e30." + base64.RawURLEncoding.EncodeToString([]byte("nope")) + ".sig",
		"no expiry":            gapUnsignedJWT(t, map[string]interface{}{"iat": now.Unix()}),
		"ended, with no iat":   gapUnsignedJWT(t, map[string]interface{}{"exp": now.Add(30 * time.Second).Unix()}),
		"iat after its expiry": gapUnsignedJWT(t, map[string]interface{}{"iat": now.Add(time.Hour).Unix(), "exp": now.Add(30 * time.Second).Unix()}),
	} {
		assert.False(t, tokenFresh(tok, now), why)
	}
	assert.True(t, tokenFresh(gapUnsignedJWT(t, map[string]interface{}{"exp": now.Add(time.Hour).Unix()}), now), "no iat: fresh while more than a minute is left")
}

func TestGroupsAreReadOnlyFromAWellFormedToken(t *testing.T) {
	assert.Nil(t, unverifiedGroups("a.b"))
	assert.Nil(t, unverifiedGroups("e30.!!!.sig"))
	assert.Nil(t, unverifiedGroups("e30."+base64.RawURLEncoding.EncodeToString([]byte(`{"groups":"dev"}`))+".sig"))
	assert.Equal(t, []string{"dev"}, unverifiedGroups(gapUnsignedJWT(t, map[string]interface{}{"groups": []string{"dev"}})))
}

func TestAPasswordSessionWhoseSSOSignInEndedIsSignedForByThePortal(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := identities(t, nil)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))

	tok, err := svc.IdentityFor(WithSignInVia(ctx, model.SignInPassword), "fionnuala", "key1")
	require.NoError(t, err, "signed in with a password, so sent as the portal's own user")
	pub, err := svc.PublicKey(ctx)
	require.NoError(t, err)
	c, err := verifyPortalIdentity(pub, tok, "key1", time.Now())
	require.NoError(t, err)
	assert.Equal(t, "fionnuala@example.com", c.Email)

	groups, held, err := svc.GroupsOf(WithSignInVia(ctx, model.SignInPassword), "fionnuala")
	require.NoError(t, err)
	assert.Empty(t, groups, "a password proves no provider groups")
	assert.True(t, held, "held to having none, as the portal's own users are")

	_, err = svc.IdentityFor(WithSignInVia(ctx, model.SignInSSO), "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err, "an SSO session still signs in again")
}
