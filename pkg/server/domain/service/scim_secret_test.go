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

func scimSecrets(t *testing.T) (*scimSecretServiceImpl, datastore.DataStore) {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	return &scimSecretServiceImpl{Store: store}, store
}

func TestScimSecretRoundTrip(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)

	created, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(created.Secret, "vsc_"+created.ID+"_"), "the secret carries its id after the prefix")
	assert.True(t, created.ExpiresAt.IsZero(), "a SCIM secret does not expire unless asked to")

	stored := &model.ScimSecret{ID: created.ID}
	require.NoError(t, store.Get(ctx, stored))
	assert.NotContains(t, stored.Hash, strings.TrimPrefix(created.Secret, "vsc_"+created.ID+"_"), "only a hash of the secret is kept")
	assert.Equal(t, "admin", stored.Creator)

	secret, err := svc.VerifyScimSecret(ctx, created.Secret, "10.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, created.ID, secret.ID)
	use := lastUse(ctx, store, model.LastUseScimSecret, created.ID)
	assert.False(t, use.At.IsZero(), "use is recorded")
	assert.Equal(t, "10.0.0.1", use.By)

	list, err := svc.ListScimSecrets(ctx)
	require.NoError(t, err)
	require.Len(t, list.Secrets, 1)
	assert.Equal(t, created.ID, list.Secrets[0].ID)
	assert.Equal(t, "10.0.0.1", list.Secrets[0].LastUsedFrom)

	require.NoError(t, svc.DeleteScimSecret(ctx, created.ID))
	_, err = svc.VerifyScimSecret(ctx, created.Secret, "")
	assert.Equal(t, bcode.ErrScimSecretInvalid, err, "a revoked secret")
	assert.Equal(t, bcode.ErrScimSecretNotFound, svc.DeleteScimSecret(ctx, created.ID))
}

func TestScimSecretRefused(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)
	created, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err)

	for name, token := range map[string]string{
		"empty":            "",
		"no prefix":        strings.TrimPrefix(created.Secret, "vsc_"),
		"a service key":    "vsk_" + strings.TrimPrefix(created.Secret, "vsc_"),
		"the wrong secret": "vsc_" + created.ID + "_0000",
		"an unknown id":    "vsc_ffffffffffffffff_" + strings.TrimPrefix(created.Secret, "vsc_"+created.ID+"_"),
		"no secret":        "vsc_" + created.ID + "_",
	} {
		_, err := svc.VerifyScimSecret(ctx, token, "")
		assert.Equal(t, bcode.ErrScimSecretInvalid, err, name)
	}

	stored := &model.ScimSecret{ID: created.ID}
	require.NoError(t, store.Get(ctx, stored))
	stored.ExpiresAt = time.Now().Add(-time.Minute)
	require.NoError(t, store.Put(ctx, stored))
	_, err = svc.VerifyScimSecret(ctx, created.Secret, "")
	assert.Equal(t, bcode.ErrScimSecretInvalid, err, "an expired secret")
}

// Two live at once lets the IdP move to a new secret before the old one is revoked.
func TestAtMostTwoScimSecretsLive(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)
	first, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err)
	_, err = svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err)
	_, err = svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	assert.Equal(t, bcode.ErrScimSecretLimit, err)

	stored := &model.ScimSecret{ID: first.ID}
	require.NoError(t, store.Get(ctx, stored))
	stored.ExpiresAt = time.Now().Add(-time.Minute)
	require.NoError(t, store.Put(ctx, stored))
	_, err = svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	assert.NoError(t, err, "an expired secret is not live")
}

func TestAScimSecretExpiresInTheFuture(t *testing.T) {
	svc, _ := scimSecrets(t)
	_, err := svc.CreateScimSecret(context.Background(), "admin", apisv1.CreateScimSecretRequest{ExpiresAt: time.Now().Add(-time.Hour)})
	assert.Equal(t, bcode.ErrScimSecretExpiry, err)
	created, err := svc.CreateScimSecret(context.Background(), "admin", apisv1.CreateScimSecretRequest{ExpiresAt: time.Now().Add(time.Hour)})
	require.NoError(t, err)
	assert.False(t, created.ExpiresAt.IsZero())
}

// A hub behind a Global Portal takes people and groups from the portal, so the IdP provisions the portal instead.
func TestAHubBehindAPortalTakesNoScimSecret(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)
	require.NoError(t, store.Add(ctx, func() *model.PortalTrust { t := model.NewPortalTrust(); t.PortalKey = "key"; return t }()))
	_, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	assert.Equal(t, bcode.ErrScimBehindPortal, err)
	list, err := svc.ListScimSecrets(ctx)
	require.NoError(t, err)
	assert.True(t, list.BehindPortal, "the settings page says so, rather than offering a secret it would refuse")
}
