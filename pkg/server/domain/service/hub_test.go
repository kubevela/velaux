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
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const (
	euKey    = "vsk_0123456789abcdef_eu"
	euKeyNew = "vsk_0123456789abcdef_rotated"
)

// reachable is a hub the portal always reaches.
func reachable(context.Context, *model.Hub, string) error { return nil }

func hubs(t *testing.T) (*hubServiceImpl, client.Client) {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "velaux-portal"}, cli)
	require.NoError(t, err)
	return &hubServiceImpl{Store: store, KubeClient: cli, Namespace: "velaux-portal", Identity: userAsIdentity{}, SysService: &loginType{dex: true}, Reach: reachable}, cli
}

// userAsIdentity proves each user to a hub with their name.
type userAsIdentity struct{ PortalIdentityService }

func (userAsIdentity) IdentityFor(_ context.Context, user, _ string) (string, error) {
	return user, nil
}

// LimitFor proves each limit as the sets it names.
func (userAsIdentity) LimitFor(_ context.Context, sets []string, _ []model.PermissionRule, _ string) (string, error) {
	return strings.Join(sets, ","), nil
}

// GroupsFor proves each user's groups as "groups:<user>".
func (userAsIdentity) GroupsFor(_ context.Context, user, _ string) (string, error) {
	return "groups:" + user, nil
}

func (userAsIdentity) GroupsOf(context.Context, string) ([]string, bool, error) {
	return nil, false, nil
}

func (userAsIdentity) PublicKey(context.Context) (string, error) {
	return "cG9ydGFsLWtleQ==", nil
}

func secretKey(t *testing.T, cli client.Client, hub string) string {
	t.Helper()
	var s corev1.Secret
	require.NoError(t, cli.Get(context.Background(), client.ObjectKey{Namespace: "velaux-portal", Name: "velaux-hub-" + hub}, &s))
	return string(s.Data["key"])
}

func TestHubRegistry(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)

	created, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu-west", Labels: map[string]string{"region": "eu"}, URL: "https://velaux.eu.example.com", Key: euKey})
	require.NoError(t, err)
	assert.Equal(t, "https://velaux.eu.example.com", created.URL)
	assert.Equal(t, euKey, secretKey(t, cli, "eu-west"), "the key is kept in a Secret of its own")

	_, err = svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu-west", URL: "https://other.example.com", Key: euKey})
	assert.Equal(t, bcode.ErrHubExists, err)

	list, err := svc.ListHubs(ctx)
	require.NoError(t, err)
	require.Len(t, list.Hubs, 1)
	assert.Equal(t, "eu", list.Hubs[0].Labels["region"])

	hub, key, err := svc.HubConnection(ctx, "eu-west")
	require.NoError(t, err)
	assert.Equal(t, "https://velaux.eu.example.com", hub.URL)
	assert.Equal(t, euKey, key, "the forwarder reads the key from the Secret")

	_, err = svc.UpdateHub(ctx, "eu-west", apisv1.UpdateHubRequest{Labels: map[string]string{"region": "eu-1"}, URL: "https://velaux.eu.example.com"})
	require.NoError(t, err)
	assert.Equal(t, euKey, secretKey(t, cli, "eu-west"), "an update with no key keeps the key")

	_, err = svc.UpdateHub(ctx, "eu-west", apisv1.UpdateHubRequest{URL: "https://velaux.eu.example.com", Key: euKeyNew})
	require.NoError(t, err)
	assert.Equal(t, euKeyNew, secretKey(t, cli, "eu-west"), "an update with a key replaces it")

	_, err = svc.UpdateHub(ctx, "us-east", apisv1.UpdateHubRequest{URL: "https://velaux.us.example.com"})
	assert.Equal(t, bcode.ErrHubNotFound, err)

	require.NoError(t, svc.DeleteHub(ctx, "eu-west"))
	err = cli.Get(ctx, client.ObjectKey{Namespace: "velaux-portal", Name: "velaux-hub-eu-west"}, &corev1.Secret{})
	assert.True(t, apierrors.IsNotFound(err), "removing a hub removes its key")
	_, _, err = svc.HubConnection(ctx, "eu-west")
	assert.Equal(t, bcode.ErrHubNotFound, err)
}

func TestHubsAreListedByName(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	for _, name := range []string{"us-east", "ap-south", "eu-west"} {
		_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: name, URL: "https://" + name + ".example.com", Key: euKey})
		require.NoError(t, err)
	}
	list, err := svc.ListHubs(ctx)
	require.NoError(t, err)
	var names []string
	for _, h := range list.Hubs {
		names = append(names, h.Name)
	}
	assert.Equal(t, []string{"ap-south", "eu-west", "us-east"}, names)
}

func TestHubRefused(t *testing.T) {
	ctx := context.Background()
	svc, _ := hubs(t)
	for name, c := range map[string]struct {
		req  apisv1.CreateHubRequest
		want error
	}{
		"a login token, not a service key": {apisv1.CreateHubRequest{Name: "eu", URL: "https://eu.example.com", Key: "eyJhbGciOi..."}, bcode.ErrHubKeyInvalid},
		"no key":                           {apisv1.CreateHubRequest{Name: "eu", URL: "https://eu.example.com"}, bcode.ErrHubKeyInvalid},
		"a relative URL":                   {apisv1.CreateHubRequest{Name: "eu", URL: "velaux.eu", Key: euKey}, bcode.ErrHubURLInvalid},
		"another scheme":                   {apisv1.CreateHubRequest{Name: "eu", URL: "ftp://eu.example.com", Key: euKey}, bcode.ErrHubURLInvalid},
		"a URL with a path":                {apisv1.CreateHubRequest{Name: "eu", URL: "https://eu.example.com/velaux", Key: euKey}, bcode.ErrHubURLInvalid},
		"plain http to another host":       {apisv1.CreateHubRequest{Name: "eu", URL: "http://eu.example.com", Key: euKey}, bcode.ErrHubURLInvalid},
	} {
		_, err := svc.CreateHub(ctx, c.req)
		assert.Equal(t, c.want, err, name)
	}
	list, err := svc.ListHubs(ctx)
	require.NoError(t, err)
	assert.Empty(t, list.Hubs, "nothing refused is kept")
}

func TestHubOverPlainHTTPOnlyOnThisMachine(t *testing.T) {
	ctx := context.Background()
	for _, u := range []string{"http://127.0.0.1:8222", "http://localhost:8222", "http://[::1]:8222"} {
		svc, _ := hubs(t)
		_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "local", URL: u, Key: euKey})
		assert.NoError(t, err, u)
	}
}

// loginType is a portal whose users sign in through dex, or locally.
type loginType struct {
	SystemInfoService
	dex bool
}

func (l *loginType) Get(context.Context) (*model.SystemInfo, error) {
	if l.dex {
		return &model.SystemInfo{LoginType: model.LoginTypeDex}, nil
	}
	return &model.SystemInfo{LoginType: model.LoginTypeLocal}, nil
}
