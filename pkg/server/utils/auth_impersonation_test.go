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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apiserver/pkg/endpoints/request"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/oam-dev/kubevela/pkg/auth"

	"github.com/kubevela/velaux/pkg/features"
	"github.com/kubevela/velaux/pkg/server/domain/model"
)

// gapSeen is who each call reached the cluster as, "velaux" for none.
type gapSeen struct {
	who []string
}

func (s *gapSeen) record(ctx context.Context) {
	if u, ok := request.UserFrom(ctx); ok {
		s.who = append(s.who, u.GetName())
		return
	}
	s.who = append(s.who, "velaux")
}

// gapRecordingClient is a fake cluster holding the ConfigMap shop/web, that
// records who every call is made as.
func gapRecordingClient(seen *gapSeen) client.Client {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "web"}}
	return fake.NewClientBuilder().WithObjects(cm).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			seen.record(ctx)
			return c.Get(ctx, key, obj, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			seen.record(ctx)
			return c.List(ctx, list, opts...)
		},
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			seen.record(ctx)
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			seen.record(ctx)
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			seen.record(ctx)
			return c.Patch(ctx, obj, patch, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			seen.record(ctx)
			return c.Delete(ctx, obj, opts...)
		},
		DeleteAllOf: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteAllOfOption) error {
			seen.record(ctx)
			return nil
		},
		SubResourceUpdate: func(ctx context.Context, c client.Client, _ string, _ client.Object, _ ...client.SubResourceUpdateOption) error {
			seen.record(ctx)
			return nil
		},
		SubResourcePatch: func(ctx context.Context, c client.Client, _ string, _ client.Object, _ client.Patch, _ ...client.SubResourcePatchOption) error {
			seen.record(ctx)
			return nil
		},
	}).Build()
}

// gapGates sets the impersonation gates for one test, restoring the defaults after.
func gapGates(t *testing.T, gates string) {
	t.Helper()
	require.NoError(t, features.APIServerMutableFeatureGate.Set(gates))
	t.Cleanup(func() {
		_ = features.APIServerMutableFeatureGate.Set("EnableImpersonation=true,EnableAdminImpersonation=true")
	})
}

func TestEveryCallOfTheAuthClientIsMadeAsTheUser(t *testing.T) {
	gapGates(t, "EnableImpersonation=true")
	seen := &gapSeen{}
	cli := NewAuthClient(gapRecordingClient(seen))
	ctx := WithUsername(context.Background(), "alice")

	cm := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "shop", Name: "web"}, cm))
	require.NoError(t, cli.List(ctx, &corev1.ConfigMapList{}))
	require.NoError(t, cli.Update(ctx, cm))
	require.NoError(t, cli.Patch(ctx, cm, client.MergeFrom(cm.DeepCopy())))
	require.NoError(t, cli.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "db"}}))
	require.NoError(t, cli.Delete(ctx, cm))
	require.NoError(t, cli.DeleteAllOf(ctx, &corev1.ConfigMap{}, client.InNamespace("shop")))
	require.NoError(t, cli.Status().Update(ctx, cm))
	require.NoError(t, cli.Status().Patch(ctx, cm, client.MergeFrom(cm.DeepCopy())))

	assert.Len(t, seen.who, 9)
	for _, who := range seen.who {
		assert.Equal(t, "alice", who, "no call goes to the cluster as VelaUX itself")
	}
}

func TestACallWithNoUserIsMadeAsVelaUXItself(t *testing.T) {
	gapGates(t, "EnableImpersonation=true")
	_, ok := request.UserFrom(ContextWithUserInfo(context.Background()))
	assert.False(t, ok, "VelaUX's own work runs as its ServiceAccount, never in a group that holds more")
}

func TestANonAdminOutsideAProjectReadsAndHoldsItsPlatformRoles(t *testing.T) {
	gapGates(t, "EnableImpersonation=true")
	ctx := WithUserRole(WithUsername(context.Background(), "alice"), []string{"definition-editor", "cluster-viewer"})
	u, ok := request.UserFrom(ContextWithUserInfo(ctx))
	require.True(t, ok)
	assert.Equal(t, "alice", u.GetName())
	assert.Equal(t, []string{UXReaderGroup, UXRoleGroupPrefix + "definition-editor", UXRoleGroupPrefix + "cluster-viewer"}, u.GetGroups())

	u, _ = request.UserFrom(ContextWithUserInfo(WithUsername(context.Background(), "bob")))
	assert.Equal(t, []string{UXReaderGroup}, u.GetGroups(), "no platform role, only reads")
}

func TestAProjectCallIsMadeInTheProjectsGroup(t *testing.T) {
	gapGates(t, "EnableImpersonation=true")
	ctx := WithProject(WithUsername(context.Background(), "alice"), "shop")
	u, ok := request.UserFrom(ContextWithUserInfo(ctx))
	require.True(t, ok)
	assert.Equal(t, []string{KubeVelaProjectGroupPrefix + "shop", auth.KubeVelaClientGroup}, u.GetGroups())
}

func TestOnlyAnAdminLeavesTheProjectGroupAndOnlyWhileTheGateAllows(t *testing.T) {
	ctx := WithUserRole(WithProject(WithUsername(context.Background(), "alice"), "shop"), []string{"app-developer"})
	gapGates(t, "EnableImpersonation=true,EnableAdminImpersonation=true")
	u, _ := request.UserFrom(ContextWithUserInfo(ctx))
	assert.Equal(t, []string{KubeVelaProjectGroupPrefix + "shop", auth.KubeVelaClientGroup}, u.GetGroups(), "not an admin")

	admin := WithUserRole(ctx, []string{"app-developer", model.RoleAdmin})
	u, _ = request.UserFrom(ContextWithUserInfo(admin))
	assert.Equal(t, "alice", u.GetName(), "an admin is still impersonated")
	assert.Equal(t, []string{UXAdminGroup}, u.GetGroups())

	gapGates(t, "EnableImpersonation=true,EnableAdminImpersonation=false")
	u, _ = request.UserFrom(ContextWithUserInfo(admin))
	assert.Equal(t, []string{KubeVelaProjectGroupPrefix + "shop", auth.KubeVelaClientGroup}, u.GetGroups(), "with the gate off, an admin is held to the project")
}

func TestAnAdminOutsideAProjectIsAnAdminWhateverTheGate(t *testing.T) {
	admin := WithUserRole(WithUsername(context.Background(), "alice"), []string{model.RoleAdmin})
	for _, gates := range []string{"EnableImpersonation=true,EnableAdminImpersonation=true", "EnableImpersonation=true,EnableAdminImpersonation=false"} {
		gapGates(t, gates)
		u, _ := request.UserFrom(ContextWithUserInfo(admin))
		assert.Equal(t, []string{UXAdminGroup}, u.GetGroups(), gates)
	}
}

func TestTheAuthClientPassesOnGetOptions(t *testing.T) {
	gapGates(t, "EnableImpersonation=true")
	var got int
	base := fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "web"}}).
		WithInterceptorFuncs(interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			got = len(opts)
			return c.Get(ctx, key, obj, opts...)
		}}).Build()
	require.NoError(t, NewAuthClient(base).Get(WithUsername(context.Background(), "alice"), client.ObjectKey{Namespace: "shop", Name: "web"}, &corev1.ConfigMap{}, client.UnsafeDisableDeepCopy))
	assert.Equal(t, 1, got)
}

func TestVelaUXsOwnRBACAndNamespaceWritesAreMadeAsItsAdminWhoeverAsked(t *testing.T) {
	gapGates(t, "EnableImpersonation=true")
	for _, ctx := range []context.Context{
		context.Background(),
		WithUserRole(WithUsername(context.Background(), "alice"), []string{"project-creator"}),
		WithProject(WithUsername(context.Background(), "alice"), "shop"),
	} {
		u, ok := request.UserFrom(ContextWithUserInfo(AsVelaUXAdmin(ctx)))
		require.True(t, ok)
		assert.Equal(t, UXServerUser, u.GetName())
		assert.Equal(t, []string{UXAdminGroup}, u.GetGroups())
	}
}

func TestVelaUXsAdminIsNotImpersonatedWithImpersonationOff(t *testing.T) {
	gapGates(t, "EnableImpersonation=false")
	_, ok := request.UserFrom(ContextWithUserInfo(AsVelaUXAdmin(context.Background())))
	assert.False(t, ok, "without impersonation every call is the ServiceAccount's")
}
