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

package utils

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apiserver/pkg/authentication/user"
	"k8s.io/apiserver/pkg/endpoints/request"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/kubevela/velaux/pkg/features"
)

func withImpersonation(t *testing.T, on bool) {
	t.Helper()
	prev := features.APIServerFeatureGate.Enabled(features.APIServerEnableImpersonation)
	require.NoError(t, features.APIServerMutableFeatureGate.SetFromMap(map[string]bool{string(features.APIServerEnableImpersonation): on}))
	t.Cleanup(func() {
		_ = features.APIServerMutableFeatureGate.SetFromMap(map[string]bool{string(features.APIServerEnableImpersonation): prev})
	})
}

func TestRequestContextCarriesTheUser(t *testing.T) {
	withImpersonation(t, true)
	req := httptest.NewRequest("GET", "/api/v1/clusters", nil)
	SetUsernameAndProjectInRequestContext(req, "gormlaith", "shop", nil)

	u, ok := request.UserFrom(req.Context())
	require.True(t, ok, "a client built from the raw kubeConfig impersonates only the user on the request context")
	assert.Equal(t, "gormlaith", u.GetName())
	assert.Contains(t, u.GetGroups(), KubeVelaProjectGroupPrefix+"shop")
}

func TestRequestContextWithoutImpersonation(t *testing.T) {
	withImpersonation(t, false)
	req := httptest.NewRequest("GET", "/api/v1/clusters", nil)
	SetUsernameAndProjectInRequestContext(req, "gormlaith", "shop", nil)

	_, ok := request.UserFrom(req.Context())
	assert.False(t, ok)
}

func TestServerClientActsAsVelaUX(t *testing.T) {
	var seen []string
	record := func(ctx context.Context) error {
		if u, ok := request.UserFrom(ctx); ok && u != nil {
			seen = append(seen, u.GetName())
		} else {
			seen = append(seen, "velaux")
		}
		return nil
	}
	base := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, _ client.WithWatch, _ client.ObjectKey, _ client.Object, _ ...client.GetOption) error {
			return record(ctx)
		},
		List: func(ctx context.Context, _ client.WithWatch, _ client.ObjectList, _ ...client.ListOption) error {
			return record(ctx)
		},
		Create: func(ctx context.Context, _ client.WithWatch, _ client.Object, _ ...client.CreateOption) error {
			return record(ctx)
		},
		Update: func(ctx context.Context, _ client.WithWatch, _ client.Object, _ ...client.UpdateOption) error {
			return record(ctx)
		},
		Patch: func(ctx context.Context, _ client.WithWatch, _ client.Object, _ client.Patch, _ ...client.PatchOption) error {
			return record(ctx)
		},
		Delete: func(ctx context.Context, _ client.WithWatch, _ client.Object, _ ...client.DeleteOption) error {
			return record(ctx)
		},
		DeleteAllOf: func(ctx context.Context, _ client.WithWatch, _ client.Object, _ ...client.DeleteAllOfOption) error {
			return record(ctx)
		},
		Apply: func(ctx context.Context, _ client.WithWatch, _ runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
			return record(ctx)
		},
		SubResourceUpdate: func(ctx context.Context, _ client.Client, _ string, _ client.Object, _ ...client.SubResourceUpdateOption) error {
			return record(ctx)
		},
		SubResourcePatch: func(ctx context.Context, _ client.Client, _ string, _ client.Object, _ client.Patch, _ ...client.SubResourcePatchOption) error {
			return record(ctx)
		},
	}).Build()

	cli := NewServerClient(base)
	ctx := request.WithUser(context.Background(), &user.DefaultInfo{Name: "gormlaith"})
	cm := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Name: "x"}, cm))
	require.NoError(t, cli.List(ctx, &corev1.ConfigMapList{}))
	require.NoError(t, cli.Create(ctx, cm))
	require.NoError(t, cli.Update(ctx, cm))
	require.NoError(t, cli.Patch(ctx, cm, client.Merge))
	require.NoError(t, cli.Delete(ctx, cm))
	require.NoError(t, cli.DeleteAllOf(ctx, cm))
	require.NoError(t, cli.Apply(ctx, corev1ac.ConfigMap("x", "y")))
	require.NoError(t, cli.Status().Update(ctx, cm))
	require.NoError(t, cli.Status().Patch(ctx, cm, client.Merge))
	for _, who := range seen {
		assert.Equal(t, "velaux", who)
	}
	assert.Len(t, seen, 10)
}
