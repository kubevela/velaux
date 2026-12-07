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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestAnUnknownServiceKeyIsNotFoundForEveryAction(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)

	_, err := svc.GetServiceKey(ctx, "0000000000000000")
	assert.Equal(t, bcode.ErrServiceKeyNotFound, err)
	_, err = svc.RotateServiceKey(ctx, "0000000000000000")
	assert.Equal(t, bcode.ErrServiceKeyNotFound, err, "no key is made in place of one that does not exist")
	assert.Equal(t, bcode.ErrServiceKeyNotFound, svc.DeleteServiceKey(ctx, "0000000000000000"))

	list, err := svc.ListServiceKeys(ctx)
	require.NoError(t, err)
	assert.Empty(t, list.Keys)
}

func TestAServiceKeyIsReadBackWithoutItsSecret(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)

	got, err := svc.GetServiceKey(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, got.ID)
	assert.Equal(t, "portal", got.Name)
	assert.Equal(t, "admin", got.Creator)
	assert.True(t, created.ExpiresAt.Equal(got.ExpiresAt))

	require.NoError(t, svc.DeleteServiceKey(ctx, created.ID))
	_, err = svc.GetServiceKey(ctx, created.ID)
	assert.Equal(t, bcode.ErrServiceKeyNotFound, err)
	_, err = svc.RotateServiceKey(ctx, created.ID)
	assert.Equal(t, bcode.ErrServiceKeyNotFound, err, "a revoked key cannot rotate itself back to life")
}

func TestADeletedIntegrationSignsNoOneIn(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := githubLike(t, idp)
	token := idp.token(t, gh("acme/shop", "refs/heads/main"))
	_, err := svc.SignIn(ctx, token)
	require.NoError(t, err)

	require.NoError(t, svc.DeleteTokenIntegration(ctx, "github"))
	_, err = svc.SignIn(ctx, token)
	assert.Equal(t, bcode.ErrTokenUntrusted, err, "not even with the verifier made before")
	res, err := svc.TestToken(ctx, token)
	require.NoError(t, err)
	assert.False(t, res.Verified)

	assert.Equal(t, bcode.ErrTokenIntegrationNotFound, svc.DeleteTokenIntegration(ctx, "github"))
	_, err = svc.GetTokenIntegration(ctx, "github")
	assert.Equal(t, bcode.ErrTokenIntegrationNotFound, err)
	_, err = svc.UpdateTokenIntegration(ctx, "github", apisv1.TokenIntegration{Name: "github", Type: model.TokenIntegrationGitHub, Issuer: idp.URL, Audience: "api://velaux"})
	assert.Equal(t, bcode.ErrTokenIntegrationNotFound, err, "an update makes no integration")
	list, err := svc.ListTokenIntegrations(ctx)
	require.NoError(t, err)
	assert.NotNil(t, list.Integrations)
	assert.Empty(t, list.Integrations)
}

func TestAnIntegrationMovedToAnotherIssuerTrustsOnlyTheNewOne(t *testing.T) {
	ctx := context.Background()
	idp, next := newIdP(t), newIdP(t)
	svc, _ := githubLike(t, idp)
	_, err := svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	require.NoError(t, err)

	got, err := svc.GetTokenIntegration(ctx, "github")
	require.NoError(t, err)
	got.Issuer = next.URL
	_, err = svc.UpdateTokenIntegration(ctx, "github", *got)
	require.NoError(t, err)

	_, err = svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	assert.Equal(t, bcode.ErrTokenUntrusted, err)
	in, err := svc.SignIn(ctx, next.token(t, gh("acme/shop", "refs/heads/main")))
	require.NoError(t, err)
	assert.Equal(t, "ci-bot", in.Account)
}

func TestAnInvalidUpdateLeavesTheIntegrationAsItWas(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := githubLike(t, idp)
	got, err := svc.GetTokenIntegration(ctx, "github")
	require.NoError(t, err)

	bad := *got
	bad.Issuer = "http://evil.example.com"
	_, err = svc.UpdateTokenIntegration(ctx, "github", bad)
	assert.Equal(t, bcode.ErrTokenIntegrationInvalid, err, "an issuer only plain http on this machine may use")

	_, err = svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	assert.NoError(t, err, "still trusting the issuer it had")
}

func TestATestedTokenSaysWhenItsAccountIsDisabled(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, store := githubLike(t, idp)
	bot := &model.User{Name: "ci-bot"}
	require.NoError(t, store.Get(ctx, bot))
	bot.Disabled = true
	require.NoError(t, store.Put(ctx, bot))

	res, err := svc.TestToken(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	require.NoError(t, err)
	assert.True(t, res.Verified)
	assert.Equal(t, "ci-bot", res.Account)
	assert.Equal(t, bcode.ErrUserDisabled.Message, res.Problem)

	res, err = svc.TestToken(ctx, idp.token(t, gh("flannan/shop", "refs/heads/main")))
	require.NoError(t, err)
	assert.True(t, res.Verified)
	assert.Equal(t, "no rule matches it", res.Problem)
	assert.Empty(t, res.Account)
}

func TestOnlyATokenNamingAnotherIssuerIsAProviderToken(t *testing.T) {
	idp := newIdP(t)
	assert.True(t, ProviderToken(idp.token(t, gh("acme/shop", "refs/heads/main"))))

	s := newSignIns(t)
	s.addUser(t, "gormlaith", model.SignInPassword)
	res, err := s.auth.Login(context.Background(), apisv1.LoginRequest{Username: "gormlaith", Password: "password1"})
	require.NoError(t, err)
	assert.False(t, ProviderToken(res.AccessToken), "VelaUX's own token")
	assert.False(t, ProviderToken("not.a.token"))
	assert.False(t, ProviderToken(""))
	assert.False(t, ProviderToken(gapUnsignedJWT(t, map[string]interface{}{"sub": "x"})), "no issuer")
}
