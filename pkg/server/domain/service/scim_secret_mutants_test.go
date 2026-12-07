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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestAHubThatCannotReadItsPortalTrustMakesNoScimSecret(t *testing.T) {
	svc, store := scimSecrets(t)
	svc.Store = mutFaulty(store, "Get", model.NewPortalTrust())
	created, err := svc.CreateScimSecret(context.Background(), "admin", apisv1.CreateScimSecretRequest{})
	assert.ErrorIs(t, err, errMutFaulty)
	assert.Nil(t, created)

	list, err := svc.ListScimSecrets(context.Background())
	assert.ErrorIs(t, err, errMutFaulty, "nor says whether it is behind a portal")
	assert.Nil(t, list)
}

func TestAHubTrustingOnlyALoginProviderIsBehindAPortal(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)

	list, err := svc.ListScimSecrets(ctx)
	require.NoError(t, err)
	assert.False(t, list.BehindPortal, "a hub that trusts no portal")
	_, err = svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err, "takes a SCIM secret")

	trust := model.NewPortalTrust()
	trust.Issuer = "https://dex.example.com"
	require.NoError(t, store.Add(ctx, trust))
	list, err = svc.ListScimSecrets(ctx)
	require.NoError(t, err)
	assert.True(t, list.BehindPortal)
	_, err = svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	assert.Equal(t, bcode.ErrScimBehindPortal, err)
}

func TestAScimSecretIsNotMadeOrListedWhenTheStoreFails(t *testing.T) {
	ctx := context.Background()
	for _, call := range []string{"List", "Add"} {
		svc, store := scimSecrets(t)
		svc.Store = mutFaulty(store, call, &model.ScimSecret{})
		created, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
		assert.ErrorIs(t, err, errMutFaulty, call)
		assert.Nil(t, created, call)
	}
	svc, store := scimSecrets(t)
	svc.Store = mutFaulty(store, "List", &model.ScimSecret{})
	_, err := svc.ListScimSecrets(ctx)
	assert.ErrorIs(t, err, errMutFaulty)

	svc.Store = mutFaulty(store, "Delete", &model.ScimSecret{})
	assert.ErrorIs(t, svc.DeleteScimSecret(ctx, "0123456789abcdef"), errMutFaulty)
}

func TestAScimSecretIsRefusedWhenTheStoreCannotReadIt(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)
	created, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err)
	svc.Store = mutFaulty(store, "Get", &model.ScimSecret{})
	secret, err := svc.VerifyScimSecret(ctx, created.Secret, "")
	assert.ErrorIs(t, err, errMutFaulty)
	assert.Nil(t, secret)
}

func TestAScimSecretWithNoIDIsInvalid(t *testing.T) {
	svc, _ := scimSecrets(t)
	_, err := svc.VerifyScimSecret(context.Background(), ScimSecretPrefix+"_"+strings.Repeat("a", 64), "")
	assert.Equal(t, bcode.ErrScimSecretInvalid, err)
}

func TestAScimSecretRecordsANewAddressAtOnce(t *testing.T) {
	ctx := context.Background()
	svc, store := scimSecrets(t)
	created, err := svc.CreateScimSecret(ctx, "admin", apisv1.CreateScimSecretRequest{})
	require.NoError(t, err)
	_, err = svc.VerifyScimSecret(ctx, created.Secret, "10.0.0.1")
	require.NoError(t, err)
	_, err = svc.VerifyScimSecret(ctx, created.Secret, "10.0.0.2")
	require.NoError(t, err)

	assert.Equal(t, "10.0.0.2", lastUse(ctx, store, model.LastUseScimSecret, created.ID).By, "a use from somewhere new is kept within the minute")
}
