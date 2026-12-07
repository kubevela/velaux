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
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// A Global Portal signs the sets a key's call is held to for each hub it
// forwards the call to, which the hub reads back with the portal's key.
func TestAHubReadsTheSetsAPortalSigned(t *testing.T) {
	ctx := context.Background()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	hub := trustSvc(t, apisv1.PortalTrust{PortalKey: base64.StdEncoding.EncodeToString(pub)})
	require.NoError(t, hub.Store.Add(ctx, &model.PermissionSet{Name: "app-support", Rules: []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}}))
	now := time.Now()

	own := []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}
	limit, err := signPortalLimit(priv, "key1", []string{"applications-read", "app-support"}, own, now, portalIdentityLifetime)
	require.NoError(t, err)
	sets, rules, err := hub.KeyLimit(ctx, limit, "key1")
	require.NoError(t, err)
	assert.Equal(t, []string{"applications-read", "app-support"}, sets)
	assert.Equal(t, own, rules, "the key's own rules come with them")

	rulesOnly, err := signPortalLimit(priv, "key1", nil, own, now, portalIdentityLifetime)
	require.NoError(t, err)
	sets, rules, err = hub.KeyLimit(ctx, rulesOnly, "key1")
	require.NoError(t, err)
	assert.Empty(t, sets)
	assert.Equal(t, own, rules)
	empty, err := signPortalLimit(priv, "key1", nil, nil, now, portalIdentityLifetime)
	require.NoError(t, err)
	_, _, err = hub.KeyLimit(ctx, empty, "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "a limit naming nothing")

	_, _, err = hub.KeyLimit(ctx, limit, "key2")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "made for another hub's key")
	missing, err := signPortalLimit(priv, "key1", []string{"applications-read", "eu-only"}, nil, now, portalIdentityLifetime)
	require.NoError(t, err)
	_, _, err = hub.KeyLimit(ctx, missing, "key1")
	assert.Equal(t, bcode.ErrKeySetMissing, err, "a set this hub lacks")

	identity, err := signPortalServiceAccount(priv, "key1", "ci-bot", now, portalIdentityLifetime)
	require.NoError(t, err)
	_, _, err = hub.KeyLimit(ctx, identity, "key1")
	assert.Equal(t, bcode.ErrIdentityInvalid, err, "an identity is no limit")
	_, err = verifyPortalIdentity(base64.StdEncoding.EncodeToString(pub), limit, "key1", now)
	assert.Error(t, err, "nor a limit an identity")
}
