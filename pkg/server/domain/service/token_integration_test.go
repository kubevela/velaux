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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestEachKindOfKeyIsSwitchedOffByItself(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	access := &machineAccessServiceImpl{Store: store}
	require.NoError(t, store.Add(ctx, &model.User{Name: "admin"}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))
	personal, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "mine", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}})
	require.NoError(t, err)
	machine, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopeService, Account: "ci-bot", Permissions: []string{model.KeyReadApplications}})
	require.NoError(t, err)
	portal, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)

	got, err := access.GetMachineAccess(ctx)
	require.NoError(t, err)
	assert.False(t, got.PersonalKeysOff || got.ServiceKeysOff, "keys are allowed until switched off")

	_, err = access.UpdateMachineAccess(ctx, apisv1.MachineAccess{ServiceKeysOff: true})
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, machine.Key, "10.0.0.1")
	assert.Equal(t, bcode.ErrServiceKeysOff, err)
	_, err = svc.RotateServiceKey(ctx, machine.ID)
	assert.Equal(t, bcode.ErrServiceKeysOff, err)
	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci2", Scope: model.ServiceKeyScopeService, Account: "ci-bot", Permissions: []string{model.KeyReadApplications}})
	assert.Equal(t, bcode.ErrServiceKeysOff, err)
	_, err = svc.VerifyServiceKey(ctx, personal.Key, "10.0.0.1")
	assert.NoError(t, err, "personal keys are left alone")
	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "mine2", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}})
	assert.NoError(t, err)

	_, err = access.UpdateMachineAccess(ctx, apisv1.MachineAccess{PersonalKeysOff: true})
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, personal.Key, "10.0.0.1")
	assert.Equal(t, bcode.ErrPersonalKeysOff, err)
	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "mine3", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}})
	assert.Equal(t, bcode.ErrPersonalKeysOff, err)
	_, err = svc.VerifyServiceKey(ctx, machine.Key, "10.0.0.1")
	assert.NoError(t, err, "switching back restores service keys, which were never deleted")

	_, err = access.UpdateMachineAccess(ctx, apisv1.MachineAccess{PersonalKeysOff: true, ServiceKeysOff: true})
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, portal.Key, "10.0.0.1")
	assert.NoError(t, err, "a portal access key carries the Global Portal's calls, not a script's")
	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal2", Scope: model.ServiceKeyScopePortal})
	assert.NoError(t, err)
}

// githubLike is an integration on idp shaped like GitHub Actions, with
// ci-bot for acme/shop's main branch, then release-bot for anything of acme's.
func githubLike(t *testing.T, idp *fakeIdP) (*tokenIntegrationServiceImpl, datastore.DataStore) {
	t.Helper()
	ctx := context.Background()
	_, store := serviceKeys(t)
	for _, n := range []string{"ci-bot", "release-bot"} {
		require.NoError(t, store.Add(ctx, &model.User{Name: n, Service: true}))
	}
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	_, err := svc.CreateTokenIntegration(ctx, apisv1.TokenIntegration{
		Name: "github", Type: model.TokenIntegrationGitHub, Issuer: idp.URL, Audience: "api://velaux",
		Rules: []apisv1.TokenRule{
			{Claims: []apisv1.ClaimMatch{{Claim: "repository", Op: model.ClaimEquals, Value: "acme/shop"}, {Claim: "ref", Op: model.ClaimEquals, Value: "refs/heads/main"}}, Account: "ci-bot", Permissions: []string{model.KeyReadApplications}},
			{Claims: []apisv1.ClaimMatch{{Claim: "repository_owner", Op: model.ClaimEquals, Value: "acme"}}, Account: "release-bot", Permissions: []string{model.KeyReadApplications}, HubLabels: []string{"env=prod"}},
		},
	})
	require.NoError(t, err)
	return svc, store
}

func gh(repo, ref string) map[string]interface{} {
	owner, _, _ := strings.Cut(repo, "/")
	return map[string]interface{}{"aud": "api://velaux", "sub": "repo:" + repo + ":ref:" + ref, "repository": repo, "repository_owner": owner, "ref": ref}
}

func TestATokenActsAsTheFirstMatchingRulesAccount(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := githubLike(t, idp)

	in, err := svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	require.NoError(t, err)
	assert.Equal(t, "ci-bot", in.Account, "the first rule that matches wins")
	assert.Equal(t, []string{"applications-read"}, in.Permissions, "kept as the set it stands for")
	assert.Empty(t, in.HubLabels)

	in, err = svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/feature")))
	require.NoError(t, err)
	assert.Equal(t, "release-bot", in.Account)
	assert.Equal(t, []string{"env=prod"}, in.HubLabels)

	_, err = svc.SignIn(ctx, idp.token(t, gh("flannan/shop", "refs/heads/main")))
	assert.Equal(t, bcode.ErrTokenNoRule, err, "a trusted token no rule names gets nothing")

	got, err := svc.GetTokenIntegration(ctx, "github")
	require.NoError(t, err)
	assert.Equal(t, "repo:acme/shop:ref:refs/heads/feature", got.LastUsedBy)
}

func TestOnlyATokenTheIntegrationTrustsSignsIn(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := githubLike(t, idp)
	other := newIdP(t)

	forged := gh("acme/shop", "refs/heads/main")
	forged["iss"] = idp.URL
	for name, tok := range map[string]string{
		"another audience":        idp.token(t, map[string]interface{}{"aud": "someone-else", "repository": "acme/shop", "ref": "refs/heads/main"}),
		"ended":                   idp.token(t, map[string]interface{}{"aud": "api://velaux", "repository": "acme/shop", "ref": "refs/heads/main", "exp": time.Now().Add(-time.Minute).Unix()}),
		"another issuer":          other.token(t, gh("acme/shop", "refs/heads/main")),
		"signed by another's key": other.token(t, forged),
		"not a token":             "not.a.token",
	} {
		_, err := svc.SignIn(ctx, tok)
		assert.Equal(t, bcode.ErrTokenUntrusted, err, name)
	}

	got, err := svc.GetTokenIntegration(ctx, "github")
	require.NoError(t, err)
	got.Disabled = true
	_, err = svc.UpdateTokenIntegration(ctx, "github", *got)
	require.NoError(t, err)
	_, err = svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	assert.Equal(t, bcode.ErrTokenUntrusted, err, "a disabled integration trusts nothing")
}

func TestRulesMatchArraysPrefixesAndGlobsOnlyWhenAllowed(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "okta-bot", Service: true}))
	access := &machineAccessServiceImpl{Store: store}
	svc := &tokenIntegrationServiceImpl{Store: store}
	rule := func(op, claim, value string) apisv1.TokenRule {
		return apisv1.TokenRule{Claims: []apisv1.ClaimMatch{{Claim: claim, Op: op, Value: value}}, Account: "okta-bot", Permissions: []string{model.KeyReadApplications}}
	}
	okta := apisv1.TokenIntegration{Name: "okta", Type: model.TokenIntegrationOkta, Issuer: idp.URL, Audience: "api://velaux"}

	okta.Rules = []apisv1.TokenRule{rule(model.ClaimGlob, "cid", "0oa*")}
	_, err := svc.CreateTokenIntegration(ctx, okta)
	assert.Equal(t, bcode.ErrTokenRuleGlob, err, "globs are off until switched on")

	okta.Rules = []apisv1.TokenRule{rule(model.ClaimEquals, "scp", "velaux.read")}
	_, err = svc.CreateTokenIntegration(ctx, okta)
	require.NoError(t, err)
	in, err := svc.SignIn(ctx, idp.token(t, map[string]interface{}{"aud": "api://velaux", "cid": "0oa1", "scp": []string{"openid", "velaux.read"}}))
	require.NoError(t, err, "a claim holding a list matches if any of it does")
	assert.Equal(t, "okta-bot", in.Account)
	_, err = svc.SignIn(ctx, idp.token(t, map[string]interface{}{"aud": "api://velaux", "scp": "velaux.readwrite"}))
	assert.Equal(t, bcode.ErrTokenNoRule, err)

	okta.Rules = []apisv1.TokenRule{rule(model.ClaimPrefix, "cid", "0oa")}
	_, err = svc.UpdateTokenIntegration(ctx, "okta", okta)
	require.NoError(t, err)
	_, err = svc.SignIn(ctx, idp.token(t, map[string]interface{}{"aud": "api://velaux", "cid": "0oa9"}))
	assert.NoError(t, err)
	_, err = svc.SignIn(ctx, idp.token(t, map[string]interface{}{"aud": "api://velaux", "cid": 7}))
	assert.Equal(t, bcode.ErrTokenNoRule, err, "only text is matched")

	_, err = access.UpdateMachineAccess(ctx, apisv1.MachineAccess{Globs: true})
	require.NoError(t, err)
	okta.Rules = []apisv1.TokenRule{rule(model.ClaimGlob, "cid", "0oa*")}
	_, err = svc.UpdateTokenIntegration(ctx, "okta", okta)
	require.NoError(t, err)
	_, err = svc.SignIn(ctx, idp.token(t, map[string]interface{}{"aud": "api://velaux", "cid": "0oa5"}))
	assert.NoError(t, err)
	_, err = access.UpdateMachineAccess(ctx, apisv1.MachineAccess{Globs: false})
	require.NoError(t, err)
	_, err = svc.SignIn(ctx, idp.token(t, map[string]interface{}{"aud": "api://velaux", "cid": "0oa5"}))
	assert.Equal(t, bcode.ErrTokenNoRule, err, "switching globs off stops glob rules matching")
}

func TestARuleOnlyEverActsAsAServiceAccountMadeHere(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, store := githubLike(t, idp)
	require.NoError(t, store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com"}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "eu-copy", Service: true, FromPortal: true}))
	for _, account := range []string{"fionnuala", "eu-copy", "nobody", ""} {
		_, err := svc.CreateTokenIntegration(ctx, apisv1.TokenIntegration{Name: "x-" + account + "x", Type: model.TokenIntegrationOIDC, Issuer: idp.URL, Audience: "a",
			Rules: []apisv1.TokenRule{{Claims: []apisv1.ClaimMatch{{Claim: "sub", Op: model.ClaimEquals, Value: "s"}}, Account: account, Permissions: []string{model.KeyReadApplications}}}})
		assert.Equal(t, bcode.ErrServiceKeyAccount, err, account)
	}
	_, err := svc.CreateTokenIntegration(ctx, apisv1.TokenIntegration{Name: "no-claims", Type: model.TokenIntegrationOIDC, Issuer: idp.URL, Audience: "a",
		Rules: []apisv1.TokenRule{{Account: "ci-bot", Permissions: []string{model.KeyReadApplications}}}})
	assert.Equal(t, bcode.ErrTokenRuleClaims, err, "a rule names at least one claim, so it never matches every token")
	for name, in := range map[string]apisv1.TokenIntegration{
		"plain http elsewhere": {Name: "a1", Type: model.TokenIntegrationOIDC, Issuer: "http://idp.example.com", Audience: "a"},
		"no audience":          {Name: "a2", Type: model.TokenIntegrationOIDC, Issuer: "https://idp.example.com"},
		"unknown type":         {Name: "a3", Type: "saml", Issuer: "https://idp.example.com", Audience: "a"},
	} {
		_, err := svc.CreateTokenIntegration(ctx, in)
		assert.Equal(t, bcode.ErrTokenIntegrationInvalid, err, name)
	}
	hubOnly := &tokenIntegrationServiceImpl{Store: store}
	_, err = hubOnly.CreateTokenIntegration(ctx, apisv1.TokenIntegration{Name: "hub", Type: model.TokenIntegrationOIDC, Issuer: idp.URL, Audience: "a",
		Rules: []apisv1.TokenRule{{Claims: []apisv1.ClaimMatch{{Claim: "sub", Op: model.ClaimEquals, Value: "s"}}, Account: "ci-bot", Permissions: []string{model.KeyJoinHubs}}}})
	assert.Equal(t, bcode.ErrServiceKeyPermissions, err, "a hub has no hubs to manage")

	tok := idp.token(t, gh("acme/shop", "refs/heads/main"))
	bot := &model.User{Name: "ci-bot"}
	require.NoError(t, store.Get(ctx, bot))
	bot.Disabled = true
	require.NoError(t, store.Put(ctx, bot))
	_, err = svc.SignIn(ctx, tok)
	assert.Equal(t, bcode.ErrUserDisabled, err)

	time.Sleep(10 * time.Millisecond)
	require.NoError(t, store.Delete(ctx, &model.User{Name: "ci-bot"}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Email: "ci@example.com", UserRoles: []string{"admin"}}))
	_, err = svc.SignIn(ctx, tok)
	assert.Equal(t, bcode.ErrTokenAccount, err, "a person of the account's name is never it")
	require.NoError(t, store.Delete(ctx, &model.User{Name: "ci-bot"}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Service: true, UserRoles: []string{"admin"}}))
	_, err = svc.SignIn(ctx, tok)
	assert.Equal(t, bcode.ErrTokenAccount, err, "nor a later service account of that name: the rule was written for the earlier one")
}

func TestATestedTokenSaysWhichRuleItWouldMatch(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := githubLike(t, idp)

	res, err := svc.TestToken(ctx, idp.token(t, gh("acme/shop", "refs/heads/feature")))
	require.NoError(t, err)
	assert.Equal(t, "github", res.Integration)
	assert.True(t, res.Verified)
	assert.Equal(t, 2, res.Rule, "rules are counted from 1, as listed")
	assert.Equal(t, "release-bot", res.Account)
	assert.Equal(t, "acme/shop", res.Claims["repository"])

	res, err = svc.TestToken(ctx, idp.token(t, map[string]interface{}{"aud": "elsewhere"}))
	require.NoError(t, err)
	assert.False(t, res.Verified)
	assert.NotEmpty(t, res.Problem, "says what is wrong with it")
	assert.Zero(t, res.Rule)
}

// Another replica's change to an integration reaches this one on its next
// sign-in: the stored record, not this replica's own edits, decides.
func TestAnIntegrationChangedOnAnotherReplicaChecksTokensTheNewWay(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, store := githubLike(t, idp)
	_, err := svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	require.NoError(t, err)

	in := &model.TokenIntegration{Name: "github"}
	require.NoError(t, store.Get(ctx, in))
	in.Audience = "api://somewhere-else"
	require.NoError(t, store.Put(ctx, in))

	_, err = svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	assert.Error(t, err, "a token for the old audience is refused")
}
