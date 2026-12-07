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
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func artifactRegistries(t *testing.T) (*artifactRegistryServiceImpl, client.Client) {
	t.Helper()
	h, cli := hubs(t)
	return &artifactRegistryServiceImpl{Store: h.Store, KubeClient: cli, Namespace: "velaux-portal"}, cli
}

func TestAPortalKeepsRegistryCredentialsInASecret(t *testing.T) {
	ctx := context.Background()
	svc, cli := artifactRegistries(t)

	r, err := svc.CreateArtifactRegistry(ctx, apisv1.CreateArtifactRegistryRequest{
		Name: "ghcr", URL: "oci://ghcr.io/acme", Username: "bot", Password: "s3cret",
	})
	require.NoError(t, err)
	assert.Equal(t, "ghcr", r.Name)
	assert.Equal(t, "oci://ghcr.io/acme", r.URL)
	assert.True(t, r.HasCredentials)
	shown, _ := json.Marshal(r)
	assert.NotContains(t, string(shown), "s3cret", "credentials are never shown")

	var s corev1.Secret
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "velaux-portal", Name: "velaux-registry-ghcr"}, &s))
	assert.Equal(t, "bot", string(s.Data["username"]))
	assert.Equal(t, "s3cret", string(s.Data["password"]))

	_, err = svc.CreateArtifactRegistry(ctx, apisv1.CreateArtifactRegistryRequest{Name: "ghcr", URL: "oci://ghcr.io/other"})
	assert.Equal(t, bcode.ErrArtifactRegistryExists, err)

	r, err = svc.UpdateArtifactRegistry(ctx, "ghcr", apisv1.UpdateArtifactRegistryRequest{URL: "oci://ghcr.io/acme/addons"})
	require.NoError(t, err)
	assert.Equal(t, "oci://ghcr.io/acme/addons", r.URL)
	conn, err := svc.ArtifactRegistryConnection(ctx, "ghcr")
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io", conn.Host)
	assert.Equal(t, "acme/addons", conn.Prefix)
	assert.Equal(t, "s3cret", conn.Password, "a change with no password keeps the one kept")

	_, err = svc.UpdateArtifactRegistry(ctx, "ghcr", apisv1.UpdateArtifactRegistryRequest{URL: "oci://ghcr.io/acme", ClearCredentials: true})
	require.NoError(t, err)
	conn, err = svc.ArtifactRegistryConnection(ctx, "ghcr")
	require.NoError(t, err)
	assert.Empty(t, conn.Username, "credentials can be cleared, for a public registry")

	list, err := svc.ListArtifactRegistries(ctx)
	require.NoError(t, err)
	require.Len(t, list.Registries, 1)
	assert.False(t, list.Registries[0].HasCredentials)

	require.NoError(t, svc.DeleteArtifactRegistry(ctx, "ghcr"))
	err = cli.Get(ctx, client.ObjectKey{Namespace: "velaux-portal", Name: "velaux-registry-ghcr"}, &s)
	assert.True(t, apierrors.IsNotFound(err), "its Secret goes with it")
	_, err = svc.ArtifactRegistryConnection(ctx, "ghcr")
	assert.Equal(t, bcode.ErrArtifactRegistryNotFound, err)
}

func TestARegistryIsAnOCIAddress(t *testing.T) {
	ctx := context.Background()
	svc, _ := artifactRegistries(t)
	for _, bad := range []apisv1.CreateArtifactRegistryRequest{
		{Name: "Not_A_Name", URL: "oci://ghcr.io"},
		{Name: "x", URL: "https://ghcr.io"},
		{Name: "x", URL: "oci://"},
		{Name: "x", URL: "oci://ghcr.io/acme?tag=1"},
		{Name: "x", URL: "oci://ghcr.io", PlainHTTP: true},
	} {
		_, err := svc.CreateArtifactRegistry(ctx, bad)
		assert.Equal(t, bcode.ErrArtifactRegistryInvalid, err, "%+v", bad)
	}
	r, err := svc.CreateArtifactRegistry(ctx, apisv1.CreateArtifactRegistryRequest{Name: "local", URL: "oci://localhost:5000", PlainHTTP: true})
	require.NoError(t, err, "plain http only for this machine")
	assert.True(t, r.PlainHTTP)
	conn, err := svc.ArtifactRegistryConnection(ctx, "local")
	require.NoError(t, err)
	assert.Equal(t, "localhost:5000", conn.Host)
	assert.Empty(t, conn.Prefix)
}
