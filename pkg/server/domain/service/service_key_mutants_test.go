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
)

func TestNoPersonalKeyIsMadeWhenTheHubCannotSayKeysAreOn(t *testing.T) {
	svc, store := serviceKeys(t)
	svc.Store = mutFaulty(store, "Get", model.NewMachineAccess())
	created, err := svc.CreateServiceKey(context.Background(), "fionnuala", apisv1.CreateServiceKeyRequest{Name: "mine", Scope: model.ServiceKeyScopePersonal, Permissions: []string{"applications-read"}})
	assert.ErrorIs(t, err, errMutFaulty)
	assert.Nil(t, created)
}

func TestAServiceKeyRecordsANewAddressAtOnce(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	created, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal-eu", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, created.Key, "10.0.0.1")
	require.NoError(t, err)
	_, err = svc.VerifyServiceKey(ctx, created.Key, "10.0.0.2")
	require.NoError(t, err)

	assert.Equal(t, "10.0.0.2", lastUse(ctx, store, model.LastUseServiceKey, created.ID).By, "a use from somewhere new is kept within the minute")
}
