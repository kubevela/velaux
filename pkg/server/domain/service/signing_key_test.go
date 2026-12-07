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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func systemInfoOnFakeCluster(t *testing.T) *systemInfoServiceImpl {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	return &systemInfoServiceImpl{Store: store, KubeClient: cli}
}

func TestSavingSettingsKeepsTheTokenSigningKey(t *testing.T) {
	defer func(old string) { signedKey = old }(signedKey)
	ctx := context.Background()
	sys := systemInfoOnFakeCluster(t)
	require.NoError(t, sys.Init(ctx))
	key := signedKey
	require.NotEmpty(t, key)

	_, err := sys.UpdateSystemInfo(ctx, apisv1.SystemInfoRequest{LoginType: "local", EnableCollection: true})
	require.NoError(t, err)
	require.NoError(t, sys.Init(ctx))
	assert.Equal(t, key, signedKey, "a save and a restart keep the key")
	info, err := sys.Get(ctx)
	require.NoError(t, err)
	assert.Empty(t, info.SignedKey, "the system info record holds no key")
}

func TestAKeyLeftInTheRecordIsNotReused(t *testing.T) {
	defer func(old string) { signedKey = old }(signedKey)
	ctx := context.Background()
	sys := systemInfoOnFakeCluster(t)
	info, err := sys.Get(ctx)
	require.NoError(t, err)
	info.SignedKey = "read-by-anyone-who-could-view-configmaps"
	require.NoError(t, sys.Store.Put(ctx, info))

	require.NoError(t, sys.Init(ctx))
	assert.NotEqual(t, "read-by-anyone-who-could-view-configmaps", signedKey)
	assert.NotEmpty(t, signedKey, "tokens are never signed with an empty key")
	stored, err := sys.Get(ctx)
	require.NoError(t, err)
	assert.Empty(t, stored.SignedKey, "and the old key is cleared from the record")
}
