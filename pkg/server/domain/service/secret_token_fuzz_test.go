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
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// The one SCIM secret and one service key each fuzz store holds, under the
// same id, and an expired secret and key.
const (
	fzSharedID     = "0123456789abcdef"
	fzScimToken    = ScimSecretPrefix + fzSharedID + "_c2NpbS1zZWNyZXQ"
	fzKeyToken     = ServiceKeyPrefix + fzSharedID + "_a2V5LXNlY3JldA"
	fzExpiredID    = "fedcba9876543210"
	fzExpiredScim  = ScimSecretPrefix + fzExpiredID + "_ZXhwaXJlZA"
	fzExpiredKey   = ServiceKeyPrefix + fzExpiredID + "_ZXhwaXJlZA"
	fzSecretSuffix = "_c2NpbS1zZWNyZXQ"
)

// fzSecretStore is a SCIM secret service and a service key service over one
// store holding the fixed secrets and keys.
func fzSecretStore(tb testing.TB) (*scimSecretServiceImpl, *serviceKeyServiceImpl) {
	tb.Helper()
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, cli)
	require.NoError(tb, err)
	secretOf := func(token string) string { return token[strings.LastIndexByte(token, '_')+1:] }
	past := time.Now().Add(-time.Hour)
	require.NoError(tb, store.Add(ctx, &model.ScimSecret{ID: fzSharedID, Hash: hashSecret(secretOf(fzScimToken))}))
	require.NoError(tb, store.Add(ctx, &model.ScimSecret{ID: fzExpiredID, Hash: hashSecret(secretOf(fzExpiredScim)), ExpiresAt: past}))
	require.NoError(tb, store.Add(ctx, &model.ServiceKey{ID: fzSharedID, Name: "portal", Scope: model.ServiceKeyScopePortal, Hash: hashSecret(secretOf(fzKeyToken))}))
	require.NoError(tb, store.Add(ctx, &model.ServiceKey{ID: fzExpiredID, Name: "old", Scope: model.ServiceKeyScopePortal, Hash: hashSecret(secretOf(fzExpiredKey)), ExpiresAt: past}))
	return &scimSecretServiceImpl{Store: store}, &serviceKeyServiceImpl{Store: store}
}

// fzSecretSeeds are the real secrets and keys, and near misses of them.
var fzSecretSeeds = []string{
	fzScimToken, fzKeyToken, fzExpiredScim, fzExpiredKey,
	"", "vsc_", "vsk_", "vsc__", "vsk__", "vsc_" + fzSharedID, "vsc_" + fzSharedID + "_",
	"vsc_" + fzSharedID + "__c2NpbS1zZWNyZXQ", "VSC_" + fzSharedID + fzSecretSuffix,
	"vsc_" + strings.ToUpper(fzSharedID) + fzSecretSuffix, "vsc_" + fzSharedID + fzSecretSuffix + " ",
	" " + fzScimToken, fzScimToken + "\x00", "vsc_vsk_" + fzSharedID + fzSecretSuffix,
	"vsk_" + fzSharedID + fzSecretSuffix, "vsc_" + fzSharedID + "_a2V5LXNlY3JldA",
	"vsc_../" + fzSharedID + fzSecretSuffix, "vsc_" + fzSharedID + "/x" + fzSecretSuffix,
	"vsc_" + strings.Repeat("a", 300) + "_x", "vsk_" + fzSharedID + "_a2V5LXNlY3JldA\n",
	"Bearer " + fzScimToken, "vsc_\u00e9_\u00e9", "vsk_" + strings.ToUpper(fzSharedID) + "_a2V5LXNlY3JldA",
}

// fzSameSecret fails tb unless token, which verified, carries real's prefix
// and secret exactly: only the spelling of its id may differ.
func fzSameSecret(tb testing.TB, token, real string) {
	tb.Helper()
	cut := func(s string) (string, string) {
		i, j := strings.IndexByte(s, '_'), strings.LastIndexByte(s, '_')
		return s[:i+1], s[j:]
	}
	wantPrefix, wantSecret := cut(real)
	require.True(tb, strings.HasPrefix(token, wantPrefix), "%q verified without the prefix of %q", token, real)
	_, secret, _ := strings.Cut(strings.TrimPrefix(token, wantPrefix), "_")
	assert.Equal(tb, wantSecret[1:], secret, "%q verified without the secret of %q", token, real)
}

// fzRefused fails tb unless err is want.
func fzRefused(tb testing.TB, err, want error, token string) {
	tb.Helper()
	require.Error(tb, err, "%q authenticated", token)
	assert.Equal(tb, want, err, "%q", token)
}

// FuzzVerifyScimSecret checks only the live SCIM secret, exactly as issued,
// verifies, and every other string is refused as an invalid SCIM secret.
func FuzzVerifyScimSecret(f *testing.F) {
	for _, s := range fzSecretSeeds {
		f.Add(s)
	}
	secrets, _ := fzSecretStore(f)
	ctx := context.Background()
	f.Fuzz(func(t *testing.T, token string) {
		got, err := secrets.VerifyScimSecret(ctx, token, "10.0.0.1")
		if token == fzScimToken {
			require.NoError(t, err)
			assert.Equal(t, fzSharedID, got.ID)
			return
		}
		if err == nil {
			fzSameSecret(t, token, fzScimToken)
			return
		}
		assert.Nil(t, got)
		fzRefused(t, err, bcode.ErrScimSecretInvalid, token)
	})
}

// FuzzVerifyServiceKey checks only the live service key, exactly as issued,
// verifies, and every other string, a SCIM secret among them, is refused as
// an invalid service key.
func FuzzVerifyServiceKey(f *testing.F) {
	for _, s := range fzSecretSeeds {
		f.Add(s)
	}
	_, keys := fzSecretStore(f)
	ctx := context.Background()
	f.Fuzz(func(t *testing.T, token string) {
		got, err := keys.VerifyServiceKey(ctx, token, "10.0.0.1")
		if token == fzKeyToken {
			require.NoError(t, err)
			assert.Equal(t, fzSharedID, got.ID)
			return
		}
		if err == nil {
			fzSameSecret(t, token, fzKeyToken)
			return
		}
		assert.Nil(t, got)
		fzRefused(t, err, bcode.ErrServiceKeyInvalid, token)
	})
}

// TestSecretIDIsExact holds a SCIM secret's and a service key's id to its exact
// spelling, though the datastore finds a record by a lower-cased key.
func TestSecretIDIsExact(t *testing.T) {
	secrets, keys := fzSecretStore(t)
	ctx := context.Background()
	_, err := secrets.VerifyScimSecret(ctx, "vsc_"+strings.ToUpper(fzSharedID)+fzSecretSuffix, "")
	assert.Error(t, err)
	_, err = keys.VerifyServiceKey(ctx, "vsk_"+strings.ToUpper(fzSharedID)+"_a2V5LXNlY3JldA", "")
	assert.Error(t, err)
}
