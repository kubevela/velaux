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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	velatypes "github.com/oam-dev/kubevela/apis/types"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func (s *signIns) withConnector(t *testing.T) {
	t.Helper()
	require.NoError(t, s.cli.Create(context.Background(), &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "okta", Labels: map[string]string{
			velatypes.LabelConfigType: velatypes.DexConnector, velatypes.LabelConfigSubType: "oidc"}},
		Data: map[string][]byte{"oidc": []byte(`{"clientID":"x","clientSecret":"y","issuer":"https://okta.example.com"}`)},
	}))
}

// installedWith starts VelaUX as an install with --login and --public-url would.
func (s *signIns) installedWith(t *testing.T, login string) error {
	t.Helper()
	s.sys.login, s.sys.publicURL = login, "https://velaux.example.com"
	s.users.login = login
	return s.sys.Init(context.Background())
}

func TestAnSSOOnlyInstallStartsWithNoPasswordSignInAnywhere(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withConnector(t)
	require.NoError(t, s.installedWith(t, LoginSSOOnly))

	info, err := s.sys.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, model.LoginTypeDex, info.LoginType)
	assert.True(t, info.SSOOnly, "no SSO admin is needed: nobody can have signed in yet")
	cfg := s.dexConfig(t)
	assert.False(t, cfg.EnablePasswordDB)
	assert.Empty(t, cfg.StaticPasswords)
	assert.Equal(t, "https://velaux.example.com/dex", cfg.Issuer)
	assert.Equal(t, []string{"https://velaux.example.com/callback"}, cfg.StaticClients[0].RedirectURIs)
	require.Len(t, cfg.Connectors, 1)

	configured, err := s.users.AdminConfigured(ctx)
	require.NoError(t, err)
	assert.True(t, configured.Configured, "no setup page: the first admin comes from the identity provider")
	_, err = s.users.InitAdmin(ctx, apisv1.InitAdminRequest{Name: "admin", Password: "password1", Email: "a@example.com"})
	assert.Equal(t, bcode.ErrAdminAlreadyConfigured, err)

	base, err := s.sys.GetSystemInfo(ctx)
	require.NoError(t, err)
	assert.True(t, base.LoginSetByInstall)
}

func TestAnSSOInstallNeedsAConnector(t *testing.T) {
	s := newSignIns(t)
	assert.ErrorContains(t, s.installedWith(t, LoginSSOOnly), "connector")
}

func TestTheInstallOwnsTheLoginSettings(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withConnector(t)
	require.NoError(t, s.installedWith(t, LoginSSOOnly))

	_, err := s.sys.UpdateSystemInfo(ctx, apisv1.SystemInfoRequest{LoginType: model.LoginTypeLocal})
	assert.Equal(t, bcode.ErrLoginSetByInstall, err)
	_, err = s.sys.SetPasswordSignIn(ctx, true, false)
	assert.Equal(t, bcode.ErrLoginSetByInstall, err)

	_, err = s.sys.UpdateSystemInfo(ctx, apisv1.SystemInfoRequest{LoginType: model.LoginTypeDex, EnableCollection: true, VelaAddress: "http://typed-in-the-browser"})
	require.NoError(t, err, "other settings still save")
	assert.Equal(t, "https://velaux.example.com/dex", s.dexConfig(t).Issuer, "the install's address wins")
	assert.False(t, s.dexConfig(t).EnablePasswordDB)
}

func TestEachStartPutsTheInstallsLoginBack(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withConnector(t)
	s.addUser(t, "admin", model.SignInPassword, AdminRole)
	info, err := s.sys.Get(ctx)
	require.NoError(t, err)
	info.LoginType = model.LoginTypeLocal
	require.NoError(t, s.store.Put(ctx, info))

	require.NoError(t, s.installedWith(t, LoginDex))
	info, err = s.sys.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, model.LoginTypeDex, info.LoginType)
	assert.False(t, info.SSOOnly)
	assert.True(t, s.dexConfig(t).EnablePasswordDB, "dex with passwords: admins keep theirs")
	assert.Len(t, s.dexConfig(t).StaticPasswords, 1)

	require.NoError(t, s.installedWith(t, LoginLocal))
	info, err = s.sys.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, model.LoginTypeLocal, info.LoginType)
}

func TestWithNoInstallLoginSettingsOwnIt(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	require.NoError(t, s.installedWith(t, ""))
	base, err := s.sys.GetSystemInfo(ctx)
	require.NoError(t, err)
	assert.False(t, base.LoginSetByInstall)
	configured, err := s.users.AdminConfigured(ctx)
	require.NoError(t, err)
	assert.False(t, configured.Configured, "today's first-visitor setup")
}
