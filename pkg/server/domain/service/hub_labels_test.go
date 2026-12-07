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

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestHubLabels(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	labels := map[string]string{"region": "eu-west-1", "env": "prod"}

	created, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: "https://eu.example.com", Key: euKey, Labels: labels})
	require.NoError(t, err)
	assert.Equal(t, labels, created.Labels)
	got, err := svc.GetHub(ctx, "eu")
	require.NoError(t, err)
	assert.Equal(t, labels, got.Labels, "labels are kept with the hub")

	updated, err := svc.UpdateHub(ctx, "eu", apisv1.UpdateHubRequest{URL: "https://eu.example.com", Labels: map[string]string{"env": "staging"}})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"env": "staging"}, updated.Labels, "an update sets the labels it is given, no more")

	for _, bad := range []map[string]string{{"not a key": "x"}, {"env": "not a value!"}} {
		_, err = svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "us", URL: "https://us.example.com", Key: euKey, Labels: bad})
		assert.Equal(t, bcode.ErrHubLabelInvalid, err, "labels follow Kubernetes label syntax: %v", bad)
		_, err = svc.UpdateHub(ctx, "eu", apisv1.UpdateHubRequest{URL: "https://eu.example.com", Labels: bad})
		assert.Equal(t, bcode.ErrHubLabelInvalid, err)
	}
}

func TestHubSettings(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)

	s, err := svc.GetHubSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, "region", s.GroupBy, "hubs group by region until a portal says otherwise")

	_, err = svc.UpdateHubSettings(ctx, apisv1.HubSettings{GroupBy: "env"})
	require.NoError(t, err)
	s, err = svc.GetHubSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, "env", s.GroupBy)

	_, err = svc.UpdateHubSettings(ctx, apisv1.HubSettings{GroupBy: ""})
	require.NoError(t, err)
	s, err = svc.GetHubSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, "", s.GroupBy, "an empty key groups no hubs")

	_, err = svc.UpdateHubSettings(ctx, apisv1.HubSettings{GroupBy: "not a key"})
	assert.Equal(t, bcode.ErrHubLabelInvalid, err)
}

func TestHubPartCarriesLabels(t *testing.T) {
	part := hubPart(apisv1.HubBase{Name: "eu", Labels: map[string]string{"region": "eu-west-1"}})
	assert.Equal(t, map[string]string{"region": "eu-west-1"}, part.Labels, "a read across hubs names each hub's labels, for grouping and filtering")
}

func TestPortalSaysWhatHubsShouldTrust(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	trust, err := svc.TrustForHubs(ctx)
	require.NoError(t, err)
	assert.Equal(t, apisv1.PortalTrust{PortalKey: "cG9ydGFsLWtleQ=="}, *trust, "with no login provider, only the portal's key")

	require.NoError(t, cli.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: DexConfigSecret, Namespace: "vela-system"},
		Data:       map[string][]byte{secretDexConfigKey: []byte("issuer: https://portal.example.com/dex\nstaticClients:\n- id: velaux\n  secret: s\n")},
	}))
	trust, err = svc.TrustForHubs(ctx)
	require.NoError(t, err)
	assert.Equal(t, apisv1.PortalTrust{Issuer: "https://portal.example.com/dex", Audience: "velaux", PortalKey: "cG9ydGFsLWtleQ=="}, *trust)

	svc.SysService = &loginType{dex: false}
	trust, err = svc.TrustForHubs(ctx)
	require.NoError(t, err)
	assert.Empty(t, trust.Issuer, "a login provider users don't sign in through is not one to trust")
}

func TestAPortalHasOneReleasePath(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)

	s, err := svc.GetHubSettings(ctx)
	require.NoError(t, err)
	assert.Empty(t, s.ReleasePath, "no path until an admin sets one")

	path := []apisv1.ReleaseStep{
		{Name: "dev", Labels: []string{"env=dev"}},
		{Name: "staging", Labels: []string{"env=staging"}},
		{Name: "prod", Labels: []string{"env=prod", "tier=1"}},
	}
	_, err = svc.UpdateReleasePath(ctx, path)
	require.NoError(t, err)
	_, err = svc.UpdateHubSettings(ctx, apisv1.HubSettings{GroupBy: "env"})
	require.NoError(t, err)
	s, err = svc.GetHubSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, path, s.ReleasePath, "setting the grouping keeps the path")
	assert.Equal(t, "env", s.GroupBy)

	_, err = svc.UpdateReleasePath(ctx, path[:1])
	require.NoError(t, err)
	s, err = svc.GetHubSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, "env", s.GroupBy, "setting the path keeps the grouping")
	assert.Equal(t, path[:1], s.ReleasePath)

	for _, bad := range [][]apisv1.ReleaseStep{
		{{Name: "", Labels: []string{"env=dev"}}},
		{{Name: "dev", Labels: nil}},
		{{Name: "dev", Labels: []string{"env"}}},
		{{Name: "dev", Labels: []string{"not a key=x"}}},
		{{Name: "dev", Labels: []string{"env=dev"}}, {Name: "dev", Labels: []string{"env=prod"}}},
	} {
		_, err = svc.UpdateReleasePath(ctx, bad)
		assert.Equal(t, bcode.ErrReleasePathInvalid, err, "%v", bad)
	}
}

func TestAHubGoesInTheFirstStepWhoseLabelsItCarries(t *testing.T) {
	path := []apisv1.ReleaseStep{
		{Name: "canary", Labels: []string{"env=prod", "canary=true"}},
		{Name: "prod", Labels: []string{"env=prod"}},
	}
	assert.Equal(t, 0, stepOf(path, map[string]string{"env": "prod", "canary": "true"}))
	assert.Equal(t, 1, stepOf(path, map[string]string{"env": "prod"}))
	assert.Equal(t, -1, stepOf(path, map[string]string{"env": "dev"}), "a hub in no step is never released to")
}
