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
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func serviceKeys(t *testing.T) (*serviceKeyServiceImpl, datastore.DataStore) {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	return &serviceKeyServiceImpl{Store: store}, store
}

func TestServiceKeyRoundTrip(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)

	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal-eu", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(created.Key, "vsk_"+created.ID+"_"), "the key carries its id after the prefix")

	stored := &model.ServiceKey{ID: created.ID}
	require.NoError(t, store.Get(ctx, stored))
	assert.NotContains(t, stored.Hash, strings.TrimPrefix(created.Key, "vsk_"+created.ID+"_"), "only a hash of the secret is kept")
	assert.Equal(t, "admin", stored.Creator)

	key, err := svc.VerifyServiceKey(ctx, created.Key, "10.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, created.ID, key.ID)
	use := lastUse(ctx, store, model.LastUseServiceKey, created.ID)
	assert.False(t, use.At.IsZero(), "use is recorded")
	assert.Equal(t, "10.0.0.1", use.By)

	list, err := svc.ListServiceKeys(ctx)
	require.NoError(t, err)
	require.Len(t, list.Keys, 1)
	assert.Equal(t, "portal-eu", list.Keys[0].Name)

	require.NoError(t, svc.DeleteServiceKey(ctx, created.ID))
	_, err = svc.VerifyServiceKey(ctx, created.Key, "")
	assert.Equal(t, bcode.ErrServiceKeyInvalid, err, "a revoked key")
}

func TestServiceKeyRefused(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)

	for name, token := range map[string]string{
		"wrong secret": "vsk_" + created.ID + "_" + strings.Repeat("0", 64),
		"unknown id":   "vsk_0000000000000000_" + strings.Repeat("0", 64),
		"no secret":    "vsk_" + created.ID,
		"empty secret": "vsk_" + created.ID + "_",
		"not a key":    "eyJhbGciOi.abc.def",
		"prefix only":  "vsk_",
		"empty":        "",
		"another id's": "vsk_" + created.ID + "x_" + strings.TrimPrefix(created.Key, "vsk_"+created.ID+"_"),
	} {
		_, err := svc.VerifyServiceKey(ctx, token, "")
		assert.Equal(t, bcode.ErrServiceKeyInvalid, err, name)
	}

	expired, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "old", Scope: model.ServiceKeyScopePortal, ExpiresAt: time.Now().Add(-time.Minute)})
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, expired.Key, "")
	assert.Equal(t, bcode.ErrServiceKeyInvalid, err, "an expired key")

	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "other", Scope: "deploy"})
	assert.Equal(t, bcode.ErrServiceKeyScope, err, "only the portal scope exists")

	// A key whose stored scope is unknown, as from a later version, is refused.
	stored := &model.ServiceKey{ID: created.ID}
	require.NoError(t, store.Get(ctx, stored))
	stored.Scope = "deploy"
	require.NoError(t, store.Put(ctx, stored))
	_, err = svc.VerifyServiceKey(ctx, created.Key, "")
	assert.Equal(t, bcode.ErrServiceKeyInvalid, err, "an unknown scope")
}

func TestGetOrCreateActingUser(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	users := &userServiceImpl{Store: store}
	require.NoError(t, store.Add(ctx, &model.User{Name: "fionnuala", UserRoles: []string{"admin"}}))

	known, err := users.GetOrCreateActingUser(ctx, "fionnuala")
	require.NoError(t, err)
	assert.Equal(t, []string{"admin"}, known.UserRoles, "a known user keeps their roles")

	created, err := users.GetOrCreateActingUser(ctx, "fiachra")
	require.NoError(t, err)
	assert.Empty(t, created.UserRoles)
	stored := &model.User{Name: "fiachra"}
	require.NoError(t, store.Get(ctx, stored))
	assert.Empty(t, stored.UserRoles, "a new user starts with no roles")
	assert.Empty(t, stored.Password, "and no password, so it can't sign in to this VelaUX directly")

	_, err = users.GetOrCreateActingUser(ctx, "Foo Bar/..")
	assert.Equal(t, bcode.ErrActAsName, err, "a user is made only with a name a user may have")
}

// A user that another call made as a service account at the same moment is
// still never acted as.
func TestActingAsAUserMadeAtTheSameMomentAsAServiceAccountIsRefused(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	racing := &addRacer{DataStore: store, first: &model.User{Name: "ci-bot", Service: true}}
	users := &userServiceImpl{Store: racing}
	_, err := users.GetOrCreateActingUser(ctx, "ci-bot")
	assert.Equal(t, bcode.ErrServiceAccountSignIn, err)
}

// addRacer is a store where first is added just before the first Add of a
// record of the same key, as another replica would.
type addRacer struct {
	datastore.DataStore
	first datastore.Entity
}

func (r *addRacer) Add(ctx context.Context, entity datastore.Entity) error {
	if r.first != nil && r.first.PrimaryKey() == entity.PrimaryKey() {
		first := r.first
		r.first = nil
		if err := r.DataStore.Add(ctx, first); err != nil {
			return err
		}
	}
	return r.DataStore.Add(ctx, entity)
}

func TestServiceKeyAllowedFrom(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)

	_, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "bad", Scope: model.ServiceKeyScopePortal, AllowedFrom: []string{"10.0.0.0/33"}})
	assert.Equal(t, bcode.ErrServiceKeyAllowedFrom, err)

	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal, AllowedFrom: []string{"10.1.0.0/16", "192.168.4.7"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"10.1.0.0/16", "192.168.4.7/32"}, created.AllowedFrom, "a bare address is one host")

	for from, ok := range map[string]bool{"10.1.2.3": true, "192.168.4.7": true, "192.168.4.8": false, "10.2.0.1": false, "": false} {
		_, err := svc.VerifyServiceKey(ctx, created.Key, from)
		if ok {
			assert.NoError(t, err, from)
		} else {
			assert.Equal(t, bcode.ErrServiceKeyInvalid, err, from)
		}
	}

	open, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "anywhere", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, open.Key, "203.0.113.9")
	assert.NoError(t, err, "a key with no addresses is usable from any")
}

func TestServiceKeyExpiresByDefault(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(DefaultServiceKeyLifetime), created.ExpiresAt, time.Minute)

	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "long", Scope: model.ServiceKeyScopePortal, ExpiresAt: time.Now().Add(2 * DefaultServiceKeyLifetime)})
	assert.Equal(t, bcode.ErrServiceKeyExpiry, err, "no key lives past DefaultServiceKeyLifetime")
}

func TestDefaultServiceKeyLifetimeIsConfigured(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)
	svc.Lifetime = 7 * 24 * time.Hour
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(7*24*time.Hour), created.ExpiresAt, time.Minute)
	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "long", Scope: model.ServiceKeyScopePortal, ExpiresAt: time.Now().Add(30 * 24 * time.Hour)})
	assert.Equal(t, bcode.ErrServiceKeyExpiry, err, "no key lives past the configured lifetime")
	rotated, err := svc.RotateServiceKey(ctx, created.ID)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(7*24*time.Hour), rotated.ExpiresAt, time.Minute)
	list, err := svc.ListServiceKeys(ctx)
	require.NoError(t, err)
	assert.Equal(t, 168, list.MaxLifetimeHours, "the page offers no longer life than a key may have")
}

func TestAHubsPersonalKeysOnlyReadApplications(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)
	_, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications, model.KeyJoinHubs}})
	assert.Equal(t, bcode.ErrServiceKeyPermissions, err, "a hub has no hubs to manage")
	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}, HubLabels: []string{"env=prod"}})
	assert.Equal(t, bcode.ErrServiceKeyPermissions, err, "nor hubs to limit a key to")
	_, err = svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}})
	assert.NoError(t, err)
}

func TestPersonalKeysNameWhatTheyMayDo(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "admin"}))
	svc.Portal = true
	for name, req := range map[string]apisv1.CreateServiceKeyRequest{
		"no permissions":              {Name: "ci", Scope: model.ServiceKeyScopePersonal},
		"a label that is no pair":     {Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyJoinHubs}, HubLabels: []string{"ci"}},
		"permissions on a portal key": {Name: "portal", Scope: model.ServiceKeyScopePortal, Permissions: []string{model.KeyJoinHubs}},
		"labels on a portal key":      {Name: "portal", Scope: model.ServiceKeyScopePortal, HubLabels: []string{"env=ci"}},
	} {
		_, err := svc.CreateServiceKey(ctx, "admin", req)
		assert.Equal(t, bcode.ErrServiceKeyPermissions, err, name)
	}
	_, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: "hubs", Permissions: []string{model.KeyJoinHubs}})
	assert.Equal(t, bcode.ErrServiceKeyScope, err, "hubs keys are personal keys now")
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadHubs, model.KeyJoinHubs}, HubLabels: []string{" env=ci "}})
	require.NoError(t, err)
	assert.Equal(t, []string{"hubs-join", "hubs-read"}, created.Permissions, "as sets, in a fixed order")
	assert.Equal(t, []string{"env=ci"}, created.HubLabels)
	rotated, err := svc.RotateServiceKey(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.Permissions, rotated.Permissions, "a rotated key may do what the old one could")
	assert.Equal(t, created.HubLabels, rotated.HubLabels)
}

func TestPersonalKeysActAsTheirCreator(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "fionnuala"}))
	svc.Portal = true
	created, err := svc.CreateServiceKey(ctx, "fionnuala", apisv1.CreateServiceKeyRequest{Name: "reader", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}, HubLabels: []string{"env=prod "}})
	require.NoError(t, err)
	assert.Equal(t, []string{"env=prod"}, created.HubLabels, "limited to some of a portal's hubs")
	_, err = svc.CreateServiceKey(ctx, "fionnuala", apisv1.CreateServiceKeyRequest{Name: "reader", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}, HubLabels: []string{"prod"}})
	assert.Equal(t, bcode.ErrServiceKeyPermissions, err)
	key, err := svc.VerifyServiceKey(ctx, created.Key, "10.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, model.ServiceKeyScopePersonal, key.Scope)
	assert.Equal(t, []string{"applications-read"}, key.Permissions, "kept as the set it stands for")
	assert.Equal(t, "fionnuala", key.Creator)
}

func TestServiceKeyRotatesItself(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)
	old, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal, AllowedFrom: []string{"10.1.0.0/16"}})
	require.NoError(t, err)

	rotated, err := svc.RotateServiceKey(ctx, old.ID)
	require.NoError(t, err)
	assert.NotEqual(t, old.ID, rotated.ID)
	assert.Equal(t, old.Name, rotated.Name)
	assert.Equal(t, old.AllowedFrom, rotated.AllowedFrom, "the new key keeps the old one's limits")
	assert.Equal(t, old.Creator, rotated.Creator)
	assert.WithinDuration(t, time.Now().Add(DefaultServiceKeyLifetime), rotated.ExpiresAt, time.Minute)

	_, err = svc.VerifyServiceKey(ctx, rotated.Key, "10.1.0.1")
	assert.NoError(t, err)
	stillOld, err := svc.VerifyServiceKey(ctx, old.Key, "10.1.0.1")
	require.NoError(t, err, "the old key keeps working a little, for calls already under way")
	assert.WithinDuration(t, time.Now().Add(serviceKeyRotationOverlap), stillOld.ExpiresAt, time.Minute)

	_, err = svc.RotateServiceKey(ctx, old.ID)
	assert.Equal(t, bcode.ErrServiceKeyRotated, err, "a key is rotated once")
}

func TestServiceKeysActAsAServiceAccountMadeHere(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "ci-bot", Service: true}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "eu-bot", Service: true, FromPortal: true}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com"}))
	req := func(account string) apisv1.CreateServiceKeyRequest {
		return apisv1.CreateServiceKeyRequest{Name: "deployer", Scope: model.ServiceKeyScopeService, Account: account, Permissions: []string{model.KeyReadApplications}}
	}

	created, err := svc.CreateServiceKey(ctx, "admin", req("ci-bot"))
	require.NoError(t, err)
	assert.Equal(t, "ci-bot", created.Account)
	key, err := svc.VerifyServiceKey(ctx, created.Key, "10.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, model.ServiceKeyScopeService, key.Scope)
	assert.Equal(t, "ci-bot", key.Account)
	assert.Equal(t, "admin", key.Creator)

	for _, account := range []string{"", "nobody", "fionnuala", "eu-bot"} {
		_, err = svc.CreateServiceKey(ctx, "admin", req(account))
		assert.Equal(t, bcode.ErrServiceKeyAccount, err, "%q is not a service account made here", account)
	}
	noPerms := req("ci-bot")
	noPerms.Permissions = nil
	_, err = svc.CreateServiceKey(ctx, "admin", noPerms)
	assert.Equal(t, bcode.ErrServiceKeyPermissions, err, "names what it may do, as a personal key does")
	personal := req("ci-bot")
	personal.Scope = model.ServiceKeyScopePersonal
	_, err = svc.CreateServiceKey(ctx, "admin", personal)
	assert.Equal(t, bcode.ErrServiceKeyAccount, err, "only a service key names an account")

	rotated, err := svc.RotateServiceKey(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "ci-bot", rotated.Account, "rotation keeps the account")
}

func TestAHubKeyMayReadWhatAHubHolds(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	for _, p := range []string{model.KeyReadApplications, model.KeyReadProjects, model.KeyReadClusters, model.KeyReadDefinitions, model.KeyReadAddons} {
		got, err := keyLimits(ctx, store, apisv1.CreateServiceKeyRequest{Scope: model.ServiceKeyScopeService, Permissions: []string{p}}, false)
		assert.NoError(t, err, p)
		assert.Equal(t, []string{KeySetFor(p)}, got.Sets)
	}
	_, err := keyLimits(ctx, store, apisv1.CreateServiceKeyRequest{Scope: model.ServiceKeyScopeService, Permissions: []string{model.KeyReadHubs}}, false)
	assert.Error(t, err, "a hub has no hubs")
}

// A key may hold rules of its own beside its sets, or instead of them, but
// not neither; its rules are checked as a set's are.
func TestAKeyMayHoldRulesOfItsOwn(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	restart := apisv1.PermissionRule{Resources: []string{"project:{projectName}/application:*/workflow:*"}, Actions: []string{"restart"}}
	got, err := keyLimits(ctx, store, apisv1.CreateServiceKeyRequest{Scope: model.ServiceKeyScopePersonal, Permissions: []string{"applications-read"}, Rules: []apisv1.PermissionRule{restart}}, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"applications-read"}, got.Sets)
	assert.Equal(t, []model.PermissionRule{{Resources: restart.Resources, Actions: restart.Actions}}, got.Rules)

	got, err = keyLimits(ctx, store, apisv1.CreateServiceKeyRequest{Scope: model.ServiceKeyScopePersonal, Rules: []apisv1.PermissionRule{restart}}, false)
	require.NoError(t, err, "rules alone")
	assert.Empty(t, got.Sets)

	for name, req := range map[string]apisv1.CreateServiceKeyRequest{
		"neither":      {Scope: model.ServiceKeyScopePersonal},
		"no actions":   {Scope: model.ServiceKeyScopePersonal, Rules: []apisv1.PermissionRule{{Resources: []string{"cluster:*"}}}},
		"no resources": {Scope: model.ServiceKeyScopePersonal, Rules: []apisv1.PermissionRule{{Actions: []string{"list"}}}},
		"odd effect":   {Scope: model.ServiceKeyScopePersonal, Rules: []apisv1.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}, Effect: "Maybe"}}},
		"a portal key": {Scope: model.ServiceKeyScopePortal, Rules: []apisv1.PermissionRule{restart}},
	} {
		_, err := keyLimits(ctx, store, req, false)
		assert.Equal(t, bcode.ErrServiceKeyPermissions, err, name)
	}
}

func TestARotatedKeyLivesAsLongAsTheKeyItReplaces(t *testing.T) {
	ctx := context.Background()
	svc, _ := serviceKeys(t)
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "one-off", Scope: model.ServiceKeyScopePortal, ExpiresAt: time.Now().Add(24 * time.Hour)})
	require.NoError(t, err)
	rotated, err := svc.RotateServiceKey(ctx, created.ID)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(24*time.Hour), rotated.ExpiresAt, time.Minute, "a day, not the longest a key may live")

	svc.Lifetime = time.Hour
	again, err := svc.RotateServiceKey(ctx, rotated.ID)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(time.Hour), again.ExpiresAt, time.Minute, "and never past the lifetime now configured")
}
