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

func hubJoiner(idp *fakeIdP) apisv1.TokenIntegration {
	return apisv1.TokenIntegration{
		Name: "ci", Type: model.TokenIntegrationGitHub, Issuer: idp.URL, Audience: "api://velaux",
		Rules: []apisv1.TokenRule{{
			Claims:      []apisv1.ClaimMatch{{Claim: "repository", Op: model.ClaimEquals, Value: "acme/platform"}},
			Account:     "hub-joiner",
			Permissions: []string{"hubs-join"},
		}},
	}
}

func TestAnInstallDeclaresWhoMayMintJoinTokens(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx), "the built-in sets, as at every start")
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}

	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))

	account := &model.User{Name: "hub-joiner"}
	require.NoError(t, store.Get(ctx, account), "the install makes the account its rule acts as")
	assert.True(t, account.Service)
	assert.True(t, account.Installed)

	in, err := svc.SignIn(ctx, idp.token(t, gh("acme/platform", "refs/heads/main")))
	require.NoError(t, err)
	assert.Equal(t, "hub-joiner", in.Account)
	assert.Equal(t, []string{"hubs-join"}, in.Permissions)

	user := &model.User{Name: "hub-joiner"}
	require.NoError(t, store.Get(ctx, user))
	perms, err := grantedPermissions(ctx, store, user, "", true)
	require.NoError(t, err)
	require.Len(t, perms, 1, "the account itself holds what its tokens may do, as a key's creator must")
	assert.Equal(t, []string{"hub:*"}, perms[0].Resources)
	assert.Equal(t, []string{"join"}, perms[0].Actions)

	got, err := svc.GetTokenIntegration(ctx, "ci")
	require.NoError(t, err)
	assert.True(t, got.Installed)
}

func TestApplyingTheSameInstallAgainChangesNothing(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}), "every replica applies it at every start")

	_, err := svc.SignIn(ctx, idp.token(t, gh("acme/platform", "refs/heads/main")))
	require.NoError(t, err)
	grants, err := listGrants(ctx, store, "")
	require.NoError(t, err)
	assert.Len(t, grants, 1)
}

func TestAnInstalledIntegrationIsChangedOnlyByTheInstall(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))

	changed := hubJoiner(idp)
	changed.Audience = "api://elsewhere"
	_, err := svc.UpdateTokenIntegration(ctx, "ci", changed)
	assert.Equal(t, bcode.ErrTokenIntegrationInstalled, err)
	assert.Equal(t, bcode.ErrTokenIntegrationInstalled, svc.DeleteTokenIntegration(ctx, "ci"))
}

func TestAnIntegrationDroppedFromTheInstallGoes(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, store := githubLike(t, idp)
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{beside(hubJoiner(idp))}))

	require.NoError(t, svc.ApplyInstalled(ctx, nil))

	_, err := svc.GetTokenIntegration(ctx, "ci")
	assert.Equal(t, bcode.ErrTokenIntegrationNotFound, err)
	account := &model.User{Name: "hub-joiner"}
	require.NoError(t, store.Get(ctx, account), "kept, for what it did")
	assert.True(t, account.Disabled)
	grants, err := listGrants(ctx, store, "")
	require.NoError(t, err)
	assert.Empty(t, grants)
	_, err = svc.GetTokenIntegration(ctx, "github")
	assert.NoError(t, err, "one made here is the install's to leave alone")
}

func TestAnInstallNeverTakesOverWhatWasMadeHere(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, store := githubLike(t, idp)
	taken := hubJoiner(idp)
	taken.Name = "github"
	people := hubJoiner(idp)
	people.Name, people.Rules[0].Account = "people", "admin"
	require.NoError(t, store.Add(ctx, &model.User{Name: "admin"}))

	people.Audience = "api://people"
	err := svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{taken, people, beside(hubJoiner(idp))})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"github": made here`)
	assert.Contains(t, err.Error(), `"admin" is not a service account`)

	got, err := svc.GetTokenIntegration(ctx, "github")
	require.NoError(t, err)
	assert.False(t, got.Installed)
	_, err = svc.GetTokenIntegration(ctx, "ci")
	assert.NoError(t, err, "the rest of the install still applies")
}

func TestTheFirstAdminCanStillBeSetUpBesideTheInstallsAccounts(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	require.NoError(t, s.store.Add(ctx, &model.User{Name: "hub-joiner", Service: true, Installed: true}))

	configured, err := s.users.AdminConfigured(ctx)
	require.NoError(t, err)
	assert.False(t, configured.Configured, "a service account is no admin: nobody could set one up")
}

func TestAnAccountAnAdminDisabledStaysDisabled(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx))
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))
	users := &userServiceImpl{Store: store, SysService: &systemInfoServiceImpl{Store: store}}
	account := &model.User{Name: "hub-joiner"}
	require.NoError(t, store.Get(ctx, account))
	require.NoError(t, users.DisableUser(ctx, account))

	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))

	require.NoError(t, store.Get(ctx, account))
	assert.True(t, account.Disabled, "only a disable the install made is the install's to undo")
	_, err := svc.SignIn(ctx, idp.token(t, gh("acme/platform", "refs/heads/main")))
	assert.Error(t, err)
}

func TestAnAccountTheInstallRetiredComesBackWhenNamedAgain(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx))
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))
	require.NoError(t, svc.ApplyInstalled(ctx, nil))

	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))

	_, err := svc.SignIn(ctx, idp.token(t, gh("acme/platform", "refs/heads/main")))
	assert.NoError(t, err)
}

func TestAChangeThatCannotApplyDisablesTheIntegration(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx))
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))
	tightened := hubJoiner(idp)
	tightened.Rules[0].Claims = append(tightened.Rules[0].Claims, apisv1.ClaimMatch{Claim: "ref", Op: model.ClaimGlob, Value: "refs/tags/*"})

	require.Error(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{tightened}), "globs are off")

	_, err := svc.SignIn(ctx, idp.token(t, gh("acme/platform", "refs/heads/main")))
	assert.Error(t, err, "the old, looser rules must not go on signing tokens in")
	got, err := svc.GetTokenIntegration(ctx, "ci")
	require.NoError(t, err)
	assert.True(t, got.Disabled)

	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))
	got, err = svc.GetTokenIntegration(ctx, "ci")
	require.NoError(t, err)
	assert.False(t, got.Disabled, "fixed in the install, it applies again")
}

func TestARefusedIntegrationGrantsItsAccountNothing(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, store := githubLike(t, idp)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx))
	taken := hubJoiner(idp)
	taken.Name, taken.Rules[0].Account = "github", "orphan-bot"

	require.Error(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{taken}))

	grants, err := listGrants(ctx, store, "")
	require.NoError(t, err)
	for _, g := range grants {
		assert.NotEqual(t, "orphan-bot", g.SubjectName, "no installed integration acts as orphan-bot, yet it holds %s", g.Set)
	}
}

func TestOnlyTheInstallsIntegrationsActAsItsAccounts(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	keys, store := serviceKeys(t)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx))
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))
	byHand := hubJoiner(idp)
	byHand.Name, byHand.Audience, byHand.Rules[0].Claims[0].Value = "by-hand", "api://tools", "acme/tools"

	_, err := svc.CreateTokenIntegration(ctx, byHand)
	assert.Equal(t, bcode.ErrTokenAccountInstalled, err, "the install disables the account when it drops it")
	_, err = keys.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "k", Scope: model.ServiceKeyScopeService, Account: "hub-joiner", Permissions: []string{"applications-read"}})
	assert.Equal(t, bcode.ErrTokenAccountInstalled, err)
}

func TestAGrantMadeByAPersonNamedInstallIsKept(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	sets := &permissionSetServiceImpl{Store: store}
	require.NoError(t, sets.Init(ctx))
	g, err := sets.Grant(ctx, "applications-read", model.AllProjects, "install", apisv1.GrantSubject{Kind: model.GrantToUser, Name: "alice"})
	require.NoError(t, err)
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}

	require.NoError(t, svc.ApplyInstalled(ctx, nil))

	assert.NoError(t, store.Get(ctx, &model.PermissionSetGrant{ID: g.ID}), "a person's grant is not the install's")
}

func TestInstalledGrantsNeverShareAnID(t *testing.T) {
	assert.NotEqual(t, installedGrantID("a", "b-c"), installedGrantID("a-b", "c"))
}

func TestAnIntegrationDeclaredTwiceIsRefused(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx))
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	first, second := hubJoiner(idp), hubJoiner(idp)
	second.Rules[0].Account, second.Rules[0].Claims[0].Value = "other-bot", "acme/other"

	err := svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{first, second})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "declared 2 times")
	_, err = svc.GetTokenIntegration(ctx, "ci")
	assert.Equal(t, bcode.ErrTokenIntegrationNotFound, err, "neither copy applies")
}

func TestTheInitAdminSecretStillAppliesBesideTheInstallsAccounts(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withInitAdminSecret("vela-system/velaux-admin")
	require.NoError(t, s.store.Add(ctx, &model.User{Name: "hub-joiner", Service: true, Installed: true}))
	s.addSecret(t, "velaux-admin", map[string]string{"username": "platform", "password": "Sup3rSecret", "email": "platform@example.com"})

	require.NoError(t, s.users.Init(ctx))

	_, err := s.users.GetUser(ctx, "platform")
	assert.NoError(t, err, "only service accounts exist, so the first admin is still to be made")
}

func TestASecondIntegrationForOneIssuerAndAudienceIsRefused(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	_, store := serviceKeys(t)
	require.NoError(t, (&permissionSetServiceImpl{Store: store}).Init(ctx))
	require.NoError(t, store.Add(ctx, &model.User{Name: "other-bot", Service: true}))
	svc := &tokenIntegrationServiceImpl{Store: store, Portal: true}
	require.NoError(t, svc.ApplyInstalled(ctx, []apisv1.TokenIntegration{hubJoiner(idp)}))
	shadow := hubJoiner(idp)
	shadow.Name, shadow.Rules[0].Account, shadow.Rules[0].Claims[0].Value = "aaa-shadow", "other-bot", "acme/other"

	_, err := svc.CreateTokenIntegration(ctx, shadow)
	assert.Equal(t, bcode.ErrTokenIntegrationSameIssuer, err, "it would take the install's tokens, sorting first")

	_, err = svc.SignIn(ctx, idp.token(t, gh("acme/platform", "refs/heads/main")))
	assert.NoError(t, err)
}

func TestAnIntegrationNamedAsOneThatExistsIsAConflict(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := githubLike(t, idp)
	again := hubJoiner(idp)
	again.Name, again.Audience, again.Rules[0].Account = "github", "api://elsewhere", "ci-bot"
	again.Rules[0].Permissions = []string{model.KeyReadApplications}

	_, err := svc.CreateTokenIntegration(ctx, again)

	assert.Equal(t, bcode.ErrTokenIntegrationExists, err)
}

// beside is in with an audience of its own, so it can sit beside githubLike's
// integration for the same issuer.
func beside(in apisv1.TokenIntegration) apisv1.TokenIntegration {
	in.Audience = "api://install"
	return in
}

func TestARuleNamingNoServiceAccountSaysSoAboutTheRule(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _ := githubLike(t, idp)
	in := hubJoiner(idp)
	in.Name, in.Audience, in.Rules[0].Account = "ci2", "api://ci2", "nobody"

	_, err := svc.CreateTokenIntegration(ctx, in)

	assert.Equal(t, bcode.ErrTokenRuleAccount, err, "the key's message talks about keys")
}

func TestAnInstalledAccountIsShownAsTheInstalls(t *testing.T) {
	assert.True(t, convertUserBase(&model.User{Name: "hub-joiner", Service: true, Installed: true}).Installed, "the Users page says the install owns it")
}
