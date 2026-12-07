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
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func localToken(t *testing.T, cli client.Client) *corev1.Secret {
	t.Helper()
	sec := &corev1.Secret{}
	if err := cli.Get(context.Background(), client.ObjectKey{Namespace: "vela-system", Name: "velaux-local-hub-join"}, sec); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		require.NoError(t, err)
	}
	return sec
}

func TestThePortalKeepsAJoinTokenForItsLocalHubUntilItJoins(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	local := LocalHub{Hubs: svc, Client: cli, Namespace: "vela-system", Secret: "velaux-local-hub-join", Hub: "local"}

	joined, err := local.Keep(ctx)
	require.NoError(t, err)
	assert.False(t, joined)
	sec := localToken(t, cli)
	require.NotNil(t, sec, "the token is written for the hub to read")
	token := string(sec.Data["token"])

	_, err = local.Keep(ctx)
	require.NoError(t, err)
	assert.Equal(t, token, string(localToken(t, cli).Data["token"]), "a token with time left is kept")

	localHubNow = func() time.Time { return time.Now().Add(joinTokenLifetime) }
	defer func() { localHubNow = time.Now }()
	_, err = local.Keep(ctx)
	require.NoError(t, err)
	renewed := string(localToken(t, cli).Data["token"])
	assert.NotEqual(t, token, renewed, "a token near its end is replaced")
	localHubNow = time.Now

	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: renewed, Name: "local", URL: "https://velaux-server.vela-system.svc:8443", Key: euKey})
	require.NoError(t, err)
	joined, err = local.Keep(ctx)
	require.NoError(t, err)
	assert.True(t, joined)
	sec = localToken(t, cli)
	require.NotNil(t, sec, "kept, so a restarted hub can still mount it")
	assert.Empty(t, sec.Data["token"], "no token is left lying about once the hub has joined")
}

func TestTheLocalHubsTokenJoinsOnlyTheLocalHub(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	local := LocalHub{Hubs: svc, Client: cli, Namespace: "vela-system", Secret: "velaux-local-hub-join", Hub: "local", URL: "https://velaux-server.vela-system.svc:8443"}
	_, err := local.Keep(ctx)
	require.NoError(t, err)
	token := string(localToken(t, cli).Data["token"])

	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: token, Name: "local", URL: "https://attacker.example.com", Key: euKey})
	assert.Error(t, err, "anyone who reads the Secret could otherwise join their own server as the local hub")
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: token, Name: "other", URL: "https://velaux-server.vela-system.svc:8443", Key: euKey})
	assert.Error(t, err)

	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: token, Name: "local", URL: "https://velaux-server.vela-system.svc:8443", Key: euKey})
	assert.NoError(t, err, "a refused join does not use the token up")
}

func TestALocalHubThePortalRemovedGetsANewToken(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	local := LocalHub{Hubs: svc, Client: cli, Namespace: "vela-system", Secret: "velaux-local-hub-join", Hub: "local", URL: "https://velaux-server.vela-system.svc:8443"}
	_, err := local.Keep(ctx)
	require.NoError(t, err)
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: string(localToken(t, cli).Data["token"]), Name: "local", URL: local.URL, Key: euKey})
	require.NoError(t, err)
	joined, err := local.Keep(ctx)
	require.NoError(t, err)
	require.True(t, joined)

	require.NoError(t, svc.DeleteHub(ctx, "local"))
	joined, err = local.Keep(ctx)

	require.NoError(t, err)
	assert.False(t, joined)
	assert.NotEmpty(t, localToken(t, cli).Data["token"], "the local hub can join again")
}

func TestALocalTokenNobodyHoldsIsRevoked(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	local := LocalHub{Hubs: svc, Client: cli, Namespace: "vela-system", Secret: "velaux-local-hub-join", Hub: "local", URL: "https://velaux-server.vela-system.svc:8443"}
	_, err := local.Keep(ctx)
	require.NoError(t, err)
	first := string(localToken(t, cli).Data["token"])

	localHubNow = func() time.Time { return time.Now().Add(joinTokenLifetime) }
	defer func() { localHubNow = time.Now }()
	_, err = local.Keep(ctx)
	require.NoError(t, err)

	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: first, Name: "local", URL: local.URL, Key: euKey})
	assert.Error(t, err, "the token it replaced is revoked, not left working until it expires")
}

func TestALocalHubRemovedBeforeItsTokenWasClearedGetsANewOne(t *testing.T) {
	ctx := context.Background()
	svc, cli := hubs(t)
	local := LocalHub{Hubs: svc, Client: cli, Namespace: "vela-system", Secret: "velaux-local-hub-join", Hub: "local", URL: "https://velaux-server.vela-system.svc:8443"}
	_, err := local.Keep(ctx)
	require.NoError(t, err)
	spent := string(localToken(t, cli).Data["token"])
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: spent, Name: "local", URL: local.URL, Key: euKey})
	require.NoError(t, err)

	require.NoError(t, svc.DeleteHub(ctx, "local"))
	joined, err := local.Keep(ctx)

	require.NoError(t, err)
	assert.False(t, joined)
	fresh := string(localToken(t, cli).Data["token"])
	assert.NotEqual(t, spent, fresh, "the used token is still within its hour, but joins nothing")
	_, err = svc.JoinHub(ctx, apisv1.JoinHubRequest{Token: fresh, Name: "local", URL: local.URL, Key: euKey})
	assert.NoError(t, err)
}
