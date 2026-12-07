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
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// putSpy is a store that notes the table of every record put to it.
type putSpy struct {
	datastore.DataStore
	tables []string
}

func (p *putSpy) Put(ctx context.Context, entity datastore.Entity) error {
	p.tables = append(p.tables, entity.TableName())
	return p.DataStore.Put(ctx, entity)
}

// Using a credential writes only its LastUse record, so an admin's change to
// the credential at the same moment (a rotation, a disable) is never undone.
func TestUsingAServiceKeyNeverWritesTheKey(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal-eu", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)
	spy := &putSpy{DataStore: store}
	svc.Store = spy
	_, err = svc.VerifyServiceKey(ctx, created.Key, "10.0.0.1")
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, created.Key, "10.0.0.2")
	require.NoError(t, err)
	assert.NotContains(t, spy.tables, (&model.ServiceKey{}).TableName())

	key, err := svc.GetServiceKey(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "10.0.0.2", key.LastUsedFrom)
	assert.False(t, key.LastUsedAt.IsZero())
	list, err := svc.ListServiceKeys(ctx)
	require.NoError(t, err)
	require.Len(t, list.Keys, 1)
	assert.Equal(t, "10.0.0.2", list.Keys[0].LastUsedFrom)

	require.NoError(t, svc.DeleteServiceKey(ctx, created.ID))
	assert.Empty(t, lastUses(ctx, store, model.LastUseServiceKey), "a deleted key's last use goes with it")
}

func TestUsingAScimSecretNeverWritesTheSecret(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)
	created, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err)
	spy := &putSpy{DataStore: store}
	svc.Store = spy
	_, err = svc.VerifyScimSecret(ctx, created.Secret, "10.0.0.1")
	require.NoError(t, err)
	_, err = svc.VerifyScimSecret(ctx, created.Secret, "10.0.0.2")
	require.NoError(t, err)
	assert.NotContains(t, spy.tables, (&model.ScimSecret{}).TableName())

	list, err := svc.ListScimSecrets(ctx)
	require.NoError(t, err)
	require.Len(t, list.Secrets, 1)
	assert.Equal(t, "10.0.0.2", list.Secrets[0].LastUsedFrom)

	require.NoError(t, svc.DeleteScimSecret(ctx, created.ID))
	assert.Empty(t, lastUses(ctx, store, model.LastUseScimSecret))
}

func TestSigningInWithATokenNeverWritesTheIntegration(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, store := githubLike(t, idp)
	spy := &putSpy{DataStore: store}
	svc.Store = spy
	_, err := svc.SignIn(ctx, idp.token(t, gh("acme/shop", "refs/heads/main")))
	require.NoError(t, err)
	assert.NotContains(t, spy.tables, (&model.TokenIntegration{}).TableName())

	got, err := svc.GetTokenIntegration(ctx, "github")
	require.NoError(t, err)
	assert.Equal(t, "repo:acme/shop:ref:refs/heads/main", got.LastUsedBy)
	list, err := svc.ListTokenIntegrations(ctx)
	require.NoError(t, err)
	require.Len(t, list.Integrations, 1)
	assert.Equal(t, "repo:acme/shop:ref:refs/heads/main", list.Integrations[0].LastUsedBy)

	require.NoError(t, svc.DeleteTokenIntegration(ctx, "github"))
	assert.Empty(t, lastUses(ctx, store, model.LastUseTokenIntegration))
}
