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
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func identities(t *testing.T, idp *fakeIdP) (*portalIdentityServiceImpl, client.Client, func(time.Duration)) {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "velaux-portal"}, cli)
	require.NoError(t, err)
	now := time.Now()
	svc := &portalIdentityServiceImpl{Store: store, KubeClient: cli, Namespace: "velaux-portal", keep: true, now: func() time.Time { return now }}
	if idp != nil {
		svc.oauth = func(context.Context) (*oauth2.Config, error) {
			return &oauth2.Config{ClientID: "velaux-portal", Endpoint: oauth2.Endpoint{TokenURL: idp.URL + "/token"}}, nil
		}
	}
	return svc, cli, func(d time.Duration) { now = now.Add(d) }
}

func TestPortalSignsForItsLocalUsers(t *testing.T) {
	ctx := context.Background()
	svc, cli, _ := identities(t, nil)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "admin", Email: "admin@example.com"}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "nomail"}))

	tok, err := svc.IdentityFor(ctx, "admin", "key1")
	require.NoError(t, err)
	pub, err := svc.PublicKey(ctx)
	require.NoError(t, err)
	c, err := verifyPortalIdentity(pub, tok, "key1", time.Now())
	require.NoError(t, err, "a hub trusting the portal's key verifies it")
	assert.Equal(t, "admin@example.com", c.Email)

	again, err := svc.IdentityFor(ctx, "admin", "key1")
	require.NoError(t, err)
	assert.Equal(t, tok, again, "reused while it has time left")

	_, err = svc.IdentityFor(ctx, "nomail", "key1")
	assert.Equal(t, bcode.ErrIdentityNoEmail, err, "hubs know people by email")

	other := &portalIdentityServiceImpl{Store: svc.Store, KubeClient: cli, Namespace: "velaux-portal"}
	samePub, err := other.PublicKey(ctx)
	require.NoError(t, err)
	assert.Equal(t, pub, samePub, "the portal's key is kept, so hubs keep trusting it")
}

func TestASignInIsRenewedOnceForManyHubs(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _, advance := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	first := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{AccessToken: "at", RefreshToken: "refresh-0"}).WithExtra(map[string]interface{}{"id_token": first})))
	advance(2 * time.Hour)

	var wg sync.WaitGroup
	tokens := make([]string, 30)
	errs := make([]error, 30)
	for i := range tokens {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tokens[i], errs[i] = svc.IdentityFor(ctx, "fionnuala", fmt.Sprintf("key%d", i))
		}(i)
	}
	wg.Wait()
	for i := range tokens {
		require.NoError(t, errs[i], "a provider takes each refresh token once, so calls for many hubs share one renewal")
		assert.Equal(t, tokens[0], tokens[i])
	}
	assert.Equal(t, 1, idp.refreshes)
}

func TestATokenIsRenewedByShareOfItsLife(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	idp.idTokenLife = time.Minute
	svc, _, advance := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	short := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "exp": time.Now().Add(time.Minute).Unix()})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{AccessToken: "at", RefreshToken: "refresh-0"}).WithExtra(map[string]interface{}{"id_token": short})))

	tok, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.Equal(t, short, tok, "a provider's short-lived token is used while most of its life is left")
	assert.Zero(t, idp.refreshes)

	advance(50 * time.Second)
	tok, err = svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.NotEqual(t, short, tok, "and renewed once most of it has gone")
	assert.Equal(t, 1, idp.refreshes)
}

func TestPortalPassesOnASignedInUsersToken(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _, advance := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))

	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err, "nothing kept: they must sign in again")

	first := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true})
	login := (&oauth2.Token{AccessToken: "at", RefreshToken: "refresh-0"}).WithExtra(map[string]interface{}{"id_token": first})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", login))

	tok, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.Equal(t, first, tok, "the token they signed in with, while it lasts")
	assert.Zero(t, idp.refreshes)

	advance(2 * time.Hour)
	tok, err = svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.NotEqual(t, first, tok, "an ended token is renewed with the refresh token")
	assert.Equal(t, 1, idp.refreshes)

	fresh := &portalIdentityServiceImpl{Store: svc.Store, KubeClient: svc.KubeClient, Namespace: "velaux-portal", now: svc.now, oauth: svc.oauth}
	again, err := fresh.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)
	assert.Equal(t, tok, again, "the renewed token is kept, for a restarted portal")
	assert.Equal(t, 1, idp.refreshes)
}

func TestDeletingAUserForgetsTheirSignIn(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, cli, _ := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	first := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{AccessToken: "at", RefreshToken: "refresh-0"}).WithExtra(map[string]interface{}{"id_token": first})))
	_, err := svc.IdentityFor(ctx, "fionnuala", "key1")
	require.NoError(t, err)

	users := &userServiceImpl{Store: svc.Store, Identity: svc, SysService: &systemInfoServiceImpl{Store: svc.Store, KubeClient: cli}}
	require.NoError(t, users.DeleteUser(ctx, "fionnuala"))
	var secret corev1.Secret
	err = cli.Get(ctx, client.ObjectKey{Namespace: "velaux-portal", Name: loginSecretName("fionnuala")}, &secret)
	assert.True(t, apierrors.IsNotFound(err), "a deleted user's refresh token is not kept")
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	_, err = svc.IdentityFor(ctx, "fionnuala", "key1")
	assert.Equal(t, bcode.ErrIdentityExpired, err, "nor their token, even if someone of that name is added again")

	assert.NoError(t, svc.ForgetLogin(ctx, "nobody"), "forgetting someone never signed in is no error")
}

func TestAHubKeepsNoSignInsToForget(t *testing.T) {
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error {
			return apierrors.NewForbidden(corev1.Resource("secrets"), "x", errors.New("a hub may not delete Secrets"))
		},
	}).Build()
	hub := &portalIdentityServiceImpl{KubeClient: cli, Namespace: "kubevela"}
	assert.NoError(t, hub.ForgetLogin(ctx, "fionnuala"), "a hub keeps no sign-ins, so deleting a user there touches no Secret")
}
