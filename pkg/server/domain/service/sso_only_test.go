/*
Copyright 2022 The KubeVela Authors.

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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"

	velatypes "github.com/oam-dev/kubevela/apis/types"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// signIns is a VelaUX with its users and sign-in services on a fake cluster.
type signIns struct {
	store datastore.DataStore
	cli   client.Client
	sys   *systemInfoServiceImpl
	users *userServiceImpl
	auth  *authenticationServiceImpl
}

func newSignIns(t *testing.T) *signIns {
	t.Helper()
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	s := &signIns{store: store, cli: cli}
	s.sys = &systemInfoServiceImpl{Store: store, KubeClient: cli}
	s.users = &userServiceImpl{Store: store, K8sClient: cli, SysService: s.sys}
	s.auth = &authenticationServiceImpl{Store: store, KubeClient: cli, SysService: s.sys, UserService: s.users}
	return s
}

// dexSubject is the subject Dex gives a user of connector.
func dexSubject(userID, connector string) string {
	msg := protowire.AppendTag(nil, 1, protowire.BytesType)
	msg = protowire.AppendString(msg, userID)
	msg = protowire.AppendTag(msg, 2, protowire.BytesType)
	msg = protowire.AppendString(msg, connector)
	return base64.RawURLEncoding.EncodeToString(msg)
}

func (s *signIns) dex(claims dexClaims) *dexHandlerImpl {
	return &dexHandlerImpl{claims: claims, Store: s.store, systemInfoService: s.sys}
}

func TestADexSubjectNamesItsConnector(t *testing.T) {
	assert.Equal(t, "local", dexConnector("CiQwOGE4Njg0Yi1kYjg4LTRiNzMtOTBhOS0zY2QxNjYxZjU0NjYSBWxvY2Fs"), "Dex's own example: its password database")
	assert.Equal(t, "github", dexConnector(dexSubject("1234", "github")))
	dn := "uid=" + strings.Repeat("a", 100) + ",ou=people,dc=example,dc=com"
	assert.Greater(t, len(dn), 127)
	assert.Equal(t, "ldap", dexConnector(dexSubject(dn, "ldap")), "a user ID of more than 127 bytes, such as an LDAP DN")
	assert.Equal(t, "", dexConnector("not a subject"))
	assert.Equal(t, "", dexConnector(""))
}

func TestASignInRecordsHowTheUserSignedIn(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	_, err := s.users.CreateUser(ctx, apisv1.CreateUserRequest{Name: "gormlaith", Email: "gormlaith@example.com", Password: "password1"})
	require.NoError(t, err)

	_, err = (&localHandlerImpl{ds: s.store, userService: s.users, username: "gormlaith", password: "password1"}).login(ctx)
	require.NoError(t, err)
	gormlaith, err := s.users.GetUser(ctx, "gormlaith")
	require.NoError(t, err)
	assert.Equal(t, model.SignInPassword, gormlaith.SignIn)

	h := s.dex(dexClaims{Email: "gormlaith@example.com", Sub: dexSubject("gormlaith", "local")})
	_, err = h.login(ctx)
	require.NoError(t, err)
	gormlaith, _ = s.users.GetUser(ctx, "gormlaith")
	assert.Equal(t, model.SignInPassword, gormlaith.SignIn, "Dex's password database is a password sign-in")
	assert.Equal(t, model.SignInPassword, h.via())

	h = s.dex(dexClaims{Email: "gormlaith@example.com", Sub: dexSubject("gormlaith", "github")})
	_, err = h.login(ctx)
	require.NoError(t, err)
	gormlaith, _ = s.users.GetUser(ctx, "gormlaith")
	assert.Equal(t, "sso:github", gormlaith.SignIn)
	assert.Equal(t, model.SignInSSO, h.via())
}

func TestATokenKeepsHowAndWhenItsUserSignedIn(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	_, err := s.users.CreateUser(ctx, apisv1.CreateUserRequest{Name: "gormlaith", Password: "password1"})
	require.NoError(t, err)

	res, err := s.auth.Login(ctx, apisv1.LoginRequest{Username: "gormlaith", Password: "password1"})
	require.NoError(t, err)
	access, err := ParseToken(res.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, model.SignInPassword, access.Via)
	assert.NotZero(t, access.SignedInAt)

	refreshed, err := s.auth.RefreshToken(ctx, res.RefreshToken)
	require.NoError(t, err)
	again, err := ParseToken(refreshed.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, model.SignInPassword, again.Via, "a refreshed session is still a password one")
	assert.Equal(t, access.SignedInAt, again.SignedInAt, "and keeps when it signed in")

	old := &model.CustomClaims{}
	old.NotBefore = 1700000000
	assert.Equal(t, model.SignInPassword, old.SignedInVia(), "a token from before this signed in with a password")
	assert.Equal(t, int64(1700000000), old.SignInTime())
}

// inDexMode switches s to SSO by dex, as Platform settings would once a connector is set.
func (s *signIns) inDexMode(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	info, err := s.sys.Get(ctx)
	require.NoError(t, err)
	info.LoginType = model.LoginTypeDex
	require.NoError(t, s.store.Put(ctx, info))
}

func (s *signIns) addUser(t *testing.T, name, signIn string, roles ...string) {
	t.Helper()
	hash, err := GeneratePasswordHash("password1")
	require.NoError(t, err)
	require.NoError(t, s.store.Add(context.Background(), &model.User{Name: name, Email: name + "@example.com", Password: hash, SignIn: signIn, UserRoles: roles}))
}

func (s *signIns) dexConfig(t *testing.T) *model.DexConfig {
	t.Helper()
	secret := &corev1.Secret{}
	require.NoError(t, s.cli.Get(context.Background(), client.ObjectKey{Namespace: "vela-system", Name: DexConfigSecret}, secret))
	cfg := &model.DexConfig{}
	require.NoError(t, yaml.Unmarshal(secret.Data[secretDexConfigKey], cfg))
	return cfg
}

func TestPasswordSignInIsSwitchedOffOnlyWithAnSSOAdmin(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "admin", model.SignInPassword, AdminRole)

	_, err := s.sys.SetPasswordSignIn(ctx, false, false)
	assert.Equal(t, bcode.ErrPasswordSignInNeedsDex, err, "with local sign-in, passwords are the only way in")

	s.inDexMode(t)
	_, err = s.sys.SetPasswordSignIn(ctx, false, false)
	assert.Equal(t, bcode.ErrPasswordSignInNoSSOAdmin, err, "no admin could sign in afterwards")

	s.addUser(t, "dearbhail", "sso:github", AdminRole)
	dearbhail, err := s.users.GetUser(ctx, "dearbhail")
	require.NoError(t, err)
	require.NoError(t, s.users.DisableUser(ctx, dearbhail))
	_, err = s.sys.SetPasswordSignIn(ctx, false, false)
	assert.Equal(t, bcode.ErrPasswordSignInNoSSOAdmin, err, "a disabled admin cannot sign in either")

	s.addUser(t, "iarlaith", "sso:github", AdminRole)
	info, err := s.sys.SetPasswordSignIn(ctx, false, false)
	require.NoError(t, err)
	assert.True(t, info.SSOOnly)
	cfg := s.dexConfig(t)
	assert.False(t, cfg.EnablePasswordDB, "Dex offers no password sign-in")
	assert.Empty(t, cfg.StaticPasswords, "and holds no admin's password")

	info, err = s.sys.SetPasswordSignIn(ctx, true, false)
	require.NoError(t, err)
	assert.False(t, info.SSOOnly)
	cfg = s.dexConfig(t)
	assert.True(t, cfg.EnablePasswordDB)
	require.Len(t, cfg.StaticPasswords, 2, "admins sign in with their passwords again")
}

func TestPasswordSignInOffIsKeptBySavingSettings(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "iarlaith", "sso:github", AdminRole)
	s.inDexMode(t)
	_, err := s.sys.SetPasswordSignIn(ctx, false, true)
	require.NoError(t, err)

	_, err = s.sys.UpdateSystemInfo(ctx, apisv1.SystemInfoRequest{LoginType: model.LoginTypeLocal})
	assert.Equal(t, bcode.ErrPasswordSignInOff, err, "local sign-in is passwords; allow them first")

	require.NoError(t, s.cli.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "github", Labels: map[string]string{
			velatypes.LabelConfigType: velatypes.DexConnector, velatypes.LabelConfigSubType: "github"}},
		Data: map[string][]byte{"github": []byte(`{"clientID":"x","clientSecret":"y"}`)},
	}))
	_, err = s.sys.UpdateSystemInfo(ctx, apisv1.SystemInfoRequest{LoginType: model.LoginTypeDex, EnableCollection: true, VelaAddress: "http://velaux.example.com"})
	require.NoError(t, err)
	got, err := s.sys.Get(ctx)
	require.NoError(t, err)
	assert.True(t, got.EnableCollection, "the settings were saved")
	assert.True(t, got.SSOOnly, "and password sign-in stays off")
	assert.NotZero(t, got.PasswordSessionsEndedAt)
	cfg := s.dexConfig(t)
	assert.False(t, cfg.EnablePasswordDB, "Dex is not handed the admins' passwords again")
	assert.Empty(t, cfg.StaticPasswords)
}

func TestEndingPasswordSessionsIsTheAdminsChoice(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "admin", model.SignInPassword, AdminRole)
	s.addUser(t, "iarlaith", "sso:github", AdminRole)
	s.inDexMode(t)
	earlier := session{via: model.SignInPassword, signedInAt: time.Now().Add(-time.Minute).Unix()}
	access, err := s.auth.generateJWTToken(&model.User{Name: "admin"}, GrantTypeAccess, time.Hour, earlier)
	require.NoError(t, err)
	refresh, err := s.auth.generateJWTToken(&model.User{Name: "admin"}, GrantTypeRefresh, 24*time.Hour, earlier)
	require.NoError(t, err)
	sso, err := s.auth.generateJWTToken(&model.User{Name: "iarlaith"}, GrantTypeAccess, time.Hour, session{via: model.SignInSSO, signedInAt: earlier.signedInAt})
	require.NoError(t, err)
	allowed := func(token string) error {
		claims, err := ParseToken(token)
		require.NoError(t, err)
		return s.auth.SessionAllowed(ctx, claims)
	}

	_, err = s.sys.SetPasswordSignIn(ctx, false, false)
	require.NoError(t, err)
	assert.NoError(t, allowed(access), "left in place, a password session runs out on its own")
	_, err = s.auth.RefreshToken(ctx, refresh)
	assert.NoError(t, err)

	_, err = s.sys.SetPasswordSignIn(ctx, true, false)
	require.NoError(t, err)
	_, err = s.sys.SetPasswordSignIn(ctx, false, true)
	require.NoError(t, err)
	assert.Equal(t, bcode.ErrPasswordSessionEnded, allowed(access), "ended, a password session is refused at once")
	_, err = s.auth.RefreshToken(ctx, refresh)
	assert.Equal(t, bcode.ErrPasswordSessionEnded, err, "and cannot be refreshed")
	assert.NoError(t, allowed(sso), "an SSO session carries on")

	_, err = s.sys.SetPasswordSignIn(ctx, true, false)
	require.NoError(t, err)
	assert.NoError(t, allowed(access), "allowed again, nothing is refused")
}

func TestDexIsNotHandedAnAdminWithNoPassword(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "admin", model.SignInPassword, AdminRole)
	require.NoError(t, s.store.Add(ctx, &model.User{Name: "kilgore", Email: "kilgore@example.com", SignIn: "sso:github", UserRoles: []string{AdminRole}}))
	s.inDexMode(t)

	_, err := s.sys.SetPasswordSignIn(ctx, true, false)
	require.NoError(t, err)
	cfg := s.dexConfig(t)
	require.Len(t, cfg.StaticPasswords, 1, "Dex refuses its whole config over a password entry with no hash")
	assert.Equal(t, "admin", cfg.StaticPasswords[0].Username)
}
