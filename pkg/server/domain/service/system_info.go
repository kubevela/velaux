/*
Copyright 2021 The KubeVela Authors.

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
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/component-base/featuregate"
	"sigs.k8s.io/controller-runtime/pkg/client"

	velatypes "github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/version"

	"github.com/kubevela/velaux/pkg/features"
	"github.com/kubevela/velaux/pkg/server/config"
	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/repository"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	v1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// SystemInfoService is service for systemInfoCollection
type SystemInfoService interface {
	Get(ctx context.Context) (*model.SystemInfo, error)
	GetSystemInfo(ctx context.Context) (*v1.SystemInfoResponse, error)
	UpdateSystemInfo(ctx context.Context, sysInfo v1.SystemInfoRequest) (*v1.SystemInfoResponse, error)
	// SetExperimentalFeature switches one of ExperimentalFeatures on or off.
	SetExperimentalFeature(ctx context.Context, feature string, enabled bool) (*v1.SystemInfo, error)
	// ExperimentalEnabled is whether an admin has switched feature on.
	ExperimentalEnabled(ctx context.Context, feature string) (bool, error)
	// SetPasswordSignIn allows or stops password sign-in under SSO by dex;
	// stopping it can also end every password session at once.
	SetPasswordSignIn(ctx context.Context, allowed, endSessions bool) (*v1.SystemInfo, error)
	Init(ctx context.Context) error
}

// The sign-in an install can set.
const (
	LoginLocal   = config.LoginLocal
	LoginDex     = config.LoginDex
	LoginSSOOnly = config.LoginSSOOnly
)

type systemInfoServiceImpl struct {
	Store      datastore.DataStore `inject:"datastore"`
	KubeClient client.Client       `inject:"kubeClient"`
	// login is the sign-in the install sets, applied at every start; empty
	// leaves it to Platform settings.
	login string
	// publicURL is the address users reach VelaUX at.
	publicURL string
	// secretNamespace is where the session signing key and Dex connectors
	// are; empty is vela-system.
	secretNamespace string
}

// NewSystemInfoService return a systemInfoCollectionService
func NewSystemInfoService(login, publicURL, secretNamespace string) SystemInfoService {
	return &systemInfoServiceImpl{login: login, publicURL: publicURL, secretNamespace: secretNamespace}
}

func (u systemInfoServiceImpl) Get(ctx context.Context) (*model.SystemInfo, error) {
	if info, err := u.stored(ctx); info != nil || err != nil {
		return info, err
	}
	// Replicas starting together each claim the install with an ID of their
	// own; the store lets one claim in, and every replica makes the install
	// under that claim's ID, which the store lets one make.
	claim := &model.Lease{Name: installClaim, Token: rand.String(16), ExpiresAt: never}
	if err := u.Store.Add(ctx, claim); errors.Is(err, datastore.ErrRecordExist) {
		if err := u.Store.Get(ctx, claim); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	// first get request will init systemInfoCollection{installId: {random}, enableCollection: true}
	info := &model.SystemInfo{}
	info.InstallID = claim.Token
	info.EnableCollection = true
	info.LoginType = model.LoginTypeLocal
	info.BaseModel = model.BaseModel{CreateTime: time.Now()}
	if err := u.Store.Add(ctx, info); err != nil && !errors.Is(err, datastore.ErrRecordExist) {
		return nil, err
	}
	return u.stored(ctx)
}

// installClaim is the record naming the install ID every replica makes the
// install with. It never ends; an install made before it is found first.
const installClaim = "install"

// never is when a claim that never ends ends: a real date, since MySQL keeps
// no zero one, and within its range.
var never = time.Date(9999, time.January, 1, 0, 0, 0, 0, time.UTC)

// stored is the install's record, or nil if there is none yet. Where there
// are several (made by two replicas at once), every read takes the one with
// the lowest install id.
func (u systemInfoServiceImpl) stored(ctx context.Context) (*model.SystemInfo, error) {
	entities, err := u.Store.List(ctx, &model.SystemInfo{}, &datastore.ListOptions{})
	if err != nil || len(entities) == 0 {
		return nil, err
	}
	info := entities[0].(*model.SystemInfo)
	for _, e := range entities[1:] {
		if other := e.(*model.SystemInfo); other.InstallID < info.InstallID {
			info = other
		}
	}
	if info.LoginType == "" {
		info.LoginType = model.LoginTypeLocal
	}
	return info, nil
}

// kubeVelaVersion is the installed controller's version, when there is a cluster to ask.
func (u systemInfoServiceImpl) kubeVelaVersion(ctx context.Context) string {
	if u.KubeClient == nil {
		return ""
	}
	return cachedKubeVelaVersion(ctx, u.KubeClient, velatypes.DefaultKubeVelaNS)
}

func (u systemInfoServiceImpl) GetSystemInfo(ctx context.Context) (*v1.SystemInfoResponse, error) {
	// first get request will init systemInfoCollection{installId: {random}, enableCollection: true}
	info, err := u.Get(ctx)
	if err != nil {
		return nil, err
	}
	base := convertInfoToBase(info)
	base.LoginSetByInstall = u.login != ""
	return &v1.SystemInfoResponse{
		SystemInfo: base,
		SystemVersion: v1.SystemVersion{
			VelaVersion:     version.VelaVersion,
			GitVersion:      version.GitRevision,
			KubeVelaVersion: u.kubeVelaVersion(ctx),
		},
		Capabilities: controllerCapabilities(ctx, u.KubeClient),
		StatisticInfo: v1.StatisticInfo{
			AppCount:                   info.StatisticInfo.AppCount,
			ClusterCount:               info.StatisticInfo.ClusterCount,
			EnableAddonList:            info.StatisticInfo.EnabledAddon,
			ComponentDefinitionTopList: info.StatisticInfo.TopKCompDef,
			TraitDefinitionTopList:     info.StatisticInfo.TopKTraitDef,
			WorkflowDefinitionTopList:  info.StatisticInfo.TopKWorkflowStepDef,
			PolicyDefinitionTopList:    info.StatisticInfo.TopKPolicyDef,
			UpdateTime:                 info.StatisticInfo.UpdateTime,
		},
	}, nil
}

func (u systemInfoServiceImpl) UpdateSystemInfo(ctx context.Context, sysInfo v1.SystemInfoRequest) (*v1.SystemInfoResponse, error) {
	info, err := u.Get(ctx)
	if err != nil {
		return nil, err
	}
	modifiedInfo := model.SystemInfo{
		SignedKey:        info.SignedKey,
		InstallID:        info.InstallID,
		EnableCollection: sysInfo.EnableCollection,
		LoginType:        sysInfo.LoginType,
		BaseModel: model.BaseModel{
			CreateTime: info.CreateTime,
			UpdateTime: time.Now(),
		},
		StatisticInfo:               info.StatisticInfo,
		DexUserDefaultProjects:      sysInfo.DexUserDefaultProjects,
		DexUserDefaultPlatformRoles: info.DexUserDefaultPlatformRoles,
		ExperimentalFeatures:        info.ExperimentalFeatures,
		SSOOnly:                     info.SSOOnly,
		PasswordSessionsEndedAt:     info.PasswordSessionsEndedAt,
	}
	if u.login != "" && sysInfo.LoginType != info.LoginType {
		return nil, bcode.ErrLoginSetByInstall
	}
	if info.SSOOnly && sysInfo.LoginType != model.LoginTypeDex {
		return nil, bcode.ErrPasswordSignInOff
	}
	if u.publicURL != "" {
		sysInfo.VelaAddress = u.publicURL
	}

	if sysInfo.LoginType == model.LoginTypeDex {
		connectors, err := u.dexConnectors(ctx)
		if err != nil {
			return nil, err
		}
		if len(connectors) < 1 {
			return nil, bcode.ErrNoDexConnector
		}
		allowed := !info.SSOOnly
		passwords, err := u.adminPasswords(ctx, allowed)
		if err != nil {
			return nil, err
		}
		if err := generateDexConfig(ctx, u.KubeClient, &model.UpdateDexConfig{
			VelaAddress:     sysInfo.VelaAddress,
			StaticPasswords: passwords,
			Connectors:      connectors,
			PasswordSignIn:  &allowed,
		}); err != nil {
			return nil, fmt.Errorf("fail to generate the dex config: %w", err)
		}
	}
	err = u.Store.Put(ctx, &modifiedInfo)
	if err != nil {
		return nil, err
	}
	return &v1.SystemInfoResponse{
		SystemInfo: v1.SystemInfo{
			PlatformID:            modifiedInfo.InstallID,
			EnableCollection:      modifiedInfo.EnableCollection,
			LoginType:             modifiedInfo.LoginType,
			ExperimentalFeatures:  enabledExperimental(modifiedInfo.ExperimentalFeatures),
			ExperimentalAvailable: availableExperimental(),
			SSOOnly:               modifiedInfo.SSOOnly,
			LoginSetByInstall:     u.login != "",
			// always use the initial createTime as system's installTime
			InstallTime: info.CreateTime,
		},
		SystemVersion: v1.SystemVersion{VelaVersion: version.VelaVersion, GitVersion: version.GitRevision},
	}, nil
}

// adminPasswords is what Dex's password database holds: each enabled admin
// with a password, while password sign-in is allowed, and nothing otherwise.
// Dex refuses its whole config over an entry with no hash.
func (u systemInfoServiceImpl) adminPasswords(ctx context.Context, allowed bool) ([]model.StaticPassword, error) {
	if !allowed {
		return nil, nil
	}
	users, err := repository.ListAdminUsers(ctx, u.Store)
	if err != nil {
		return nil, err
	}
	var passwords []model.StaticPassword
	for _, user := range users {
		if user.Disabled || user.Password == "" {
			continue
		}
		passwords = append(passwords, model.StaticPassword{
			Email:    user.Email,
			Hash:     user.Password,
			Username: user.Name,
		})
	}
	return passwords, nil
}

func (u systemInfoServiceImpl) SetPasswordSignIn(ctx context.Context, allowed, endSessions bool) (*v1.SystemInfo, error) {
	if u.login != "" {
		return nil, bcode.ErrLoginSetByInstall
	}
	info, err := u.Get(ctx)
	if err != nil {
		return nil, err
	}
	if !allowed {
		if info.LoginType != model.LoginTypeDex {
			return nil, bcode.ErrPasswordSignInNeedsDex
		}
		ok, err := u.ssoAdminExists(ctx)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, bcode.ErrPasswordSignInNoSSOAdmin
		}
	}
	if info.LoginType == model.LoginTypeDex {
		passwords, err := u.adminPasswords(ctx, allowed)
		if err != nil {
			return nil, err
		}
		if err := generateDexConfig(ctx, u.KubeClient, &model.UpdateDexConfig{StaticPasswords: passwords, PasswordSignIn: &allowed}); err != nil {
			return nil, fmt.Errorf("fail to generate the dex config: %w", err)
		}
	}
	info.SSOOnly = !allowed
	switch {
	case allowed:
		info.PasswordSessionsEndedAt = 0
	case endSessions:
		info.PasswordSessionsEndedAt = time.Now().Unix()
	}
	if err := u.Store.Put(ctx, info); err != nil {
		return nil, err
	}
	out := convertInfoToBase(info)
	return &out, nil
}

// ssoAdminExists is whether an enabled admin last signed in through SSO, so
// an admin can still sign in once passwords cannot.
func (u systemInfoServiceImpl) ssoAdminExists(ctx context.Context) (bool, error) {
	admins, err := signInAdmins(ctx, u.Store, true)
	if err != nil {
		return false, err
	}
	return len(admins) > 0, nil
}

func (u systemInfoServiceImpl) Init(ctx context.Context) error {
	info, err := u.Get(ctx)
	if err != nil {
		return err
	}
	key, err := u.loadSigningKey(ctx, info.InstallID)
	if err != nil {
		return err
	}
	signedKey = key
	if info.SignedKey != "" {
		info.SignedKey = ""
		if err := u.Store.Put(ctx, info); err != nil {
			return err
		}
	}
	if u.login != "" {
		return u.applyInstallLogin(ctx, info)
	}
	_, err = initDexConfig(ctx, u.KubeClient, "http://velaux.com")
	return err
}

// applyInstallLogin sets the sign-in the install asks for. Password sessions
// end when it moves to sso-only, since there is no admin to ask.
func (u systemInfoServiceImpl) applyInstallLogin(ctx context.Context, info *model.SystemInfo) error {
	ssoOnly := u.login == LoginSSOOnly
	switch {
	case !ssoOnly:
		info.PasswordSessionsEndedAt = 0
	case !info.SSOOnly:
		info.PasswordSessionsEndedAt = time.Now().Unix()
	}
	info.LoginType, info.SSOOnly = model.LoginTypeLocal, ssoOnly
	if u.login != LoginLocal {
		info.LoginType = model.LoginTypeDex
		connectors, err := u.dexConnectors(ctx)
		if err != nil {
			return err
		}
		if len(connectors) == 0 {
			return fmt.Errorf("--sso needs a Dex connector, and there is none in %s", u.connectorNamespace())
		}
		allowed := !ssoOnly
		passwords, err := u.adminPasswords(ctx, allowed)
		if err != nil {
			return err
		}
		if err := generateDexConfig(ctx, u.KubeClient, &model.UpdateDexConfig{
			VelaAddress:     u.publicURL,
			StaticPasswords: passwords,
			Connectors:      connectors,
			PasswordSignIn:  &allowed,
		}); err != nil {
			return fmt.Errorf("fail to generate the dex config: %w", err)
		}
	}
	return u.Store.Put(ctx, info)
}

const (
	// tokenSigningKeyPrefix names the Secret holding the key an install signs
	// access and refresh tokens with, one per install, so installs sharing a
	// cluster never take each other's sessions. It is kept out of the system
	// info record: the default datastore stores records in ConfigMaps, which
	// the built-in view role can read, and the key mints tokens for any user.
	tokenSigningKeyPrefix = "velaux-token-signing-key-"
	tokenSigningKeyField  = "key"
	installAnnotation     = "velaux.oam.dev/install"
)

// tokenSigningKeyName is the Secret in ns, or vela-system when empty, holding
// install's token signing key.
func tokenSigningKeyName(ns, install string) types.NamespacedName {
	if ns == "" {
		ns = velatypes.DefaultKubeVelaNS
	}
	sum := sha256.Sum256([]byte(install))
	return types.NamespacedName{Name: tokenSigningKeyPrefix + hex.EncodeToString(sum[:8]), Namespace: ns}
}

func (u systemInfoServiceImpl) connectorNamespace() string {
	if u.secretNamespace == "" {
		return velatypes.DefaultKubeVelaNS
	}
	return u.secretNamespace
}

func (u systemInfoServiceImpl) dexConnectors(ctx context.Context) ([]map[string]interface{}, error) {
	return utils.GetDexConnectorsIn(ctx, u.KubeClient, u.connectorNamespace())
}

func (u systemInfoServiceImpl) loadSigningKey(ctx context.Context, install string) (string, error) {
	return loadTokenSigningKey(ctx, u.KubeClient, u.secretNamespace, install)
}

// loadTokenSigningKey returns install's token signing key, creating its Secret
// on first start. A key found in an older system info record is not reused,
// since it may have been read.
func loadTokenSigningKey(ctx context.Context, cli client.Client, ns, install string) (string, error) {
	ctx = utils.AsVelaUXAdmin(ctx)
	name := tokenSigningKeyName(ns, install)
	secret := &corev1.Secret{}
	err := cli.Get(ctx, name, secret)
	if err == nil {
		if key := secret.Data[tokenSigningKeyField]; len(key) > 0 {
			return string(key), nil
		}
		return "", fmt.Errorf("secret %s holds no %q", name, tokenSigningKeyField)
	}
	if !kerrors.IsNotFound(err) {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := cryptorand.Read(raw); err != nil {
		return "", err
	}
	key := base64.RawURLEncoding.EncodeToString(raw)
	secret = &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name.Name, Namespace: name.Namespace, Annotations: map[string]string{installAnnotation: install}},
		Type:       corev1.SecretTypeOpaque,
		Data:       map[string][]byte{tokenSigningKeyField: []byte(key)},
	}
	if err := cli.Create(ctx, secret); err != nil {
		if kerrors.IsAlreadyExists(err) {
			// Another replica created it first; use its key.
			return loadTokenSigningKey(ctx, cli, ns, install)
		}
		return "", err
	}
	return key, nil
}

func convertInfoToBase(info *model.SystemInfo) v1.SystemInfo {
	return v1.SystemInfo{
		PlatformID:                  info.InstallID,
		EnableCollection:            info.EnableCollection,
		LoginType:                   info.LoginType,
		InstallTime:                 info.CreateTime,
		DexUserDefaultProjects:      info.DexUserDefaultProjects,
		DexUserDefaultPlatformRoles: info.DexUserDefaultPlatformRoles,
		ExperimentalFeatures:        enabledExperimental(info.ExperimentalFeatures),
		ExperimentalAvailable:       availableExperimental(),
		SSOOnly:                     info.SSOOnly,
	}
}

// ExperimentalReleases is releases on a Global Portal: staging, deploying and
// promoting along a release path, with release watches and their registries.
const ExperimentalReleases = "releases"

// ExperimentalFeatures are the experimental features an admin may switch on,
// each with the feature gate VelaUX must be started with to offer it.
var ExperimentalFeatures = map[string]featuregate.Feature{ExperimentalReleases: features.APIServerEnableRollouts}

// availableExperimental is each experimental feature whose gate is on, sorted.
func availableExperimental() []string {
	var out []string
	for feature, gate := range ExperimentalFeatures {
		if features.APIServerFeatureGate.Enabled(gate) {
			out = append(out, feature)
		}
	}
	sort.Strings(out)
	return out
}

// enabledExperimental is each of on whose gate is on. What an admin switched on
// is kept while its gate is off, and reads as off.
func enabledExperimental(on []string) []string {
	return slices.DeleteFunc(slices.Clone(on), func(f string) bool { return !slices.Contains(availableExperimental(), f) })
}

func (u systemInfoServiceImpl) SetExperimentalFeature(ctx context.Context, feature string, enabled bool) (*v1.SystemInfo, error) {
	if _, known := ExperimentalFeatures[feature]; !known {
		return nil, bcode.ErrExperimentalFeatureUnknown
	}
	if !slices.Contains(availableExperimental(), feature) {
		return nil, bcode.ErrExperimentalFeatureNotEnabled
	}
	info, err := u.Get(ctx)
	if err != nil {
		return nil, err
	}
	on := slices.DeleteFunc(slices.Clone(info.ExperimentalFeatures), func(f string) bool { return f == feature })
	if enabled {
		on = append(on, feature)
	}
	sort.Strings(on)
	info.ExperimentalFeatures = on
	if err := u.Store.Put(ctx, info); err != nil {
		return nil, err
	}
	out := convertInfoToBase(info)
	return &out, nil
}

func (u systemInfoServiceImpl) ExperimentalEnabled(ctx context.Context, feature string) (bool, error) {
	info, err := u.Get(ctx)
	if err != nil {
		return false, err
	}
	return slices.Contains(enabledExperimental(info.ExperimentalFeatures), feature), nil
}
