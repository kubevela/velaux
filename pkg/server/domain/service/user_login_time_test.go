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
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
)

// loginTimeStore is a kubeapi datastore holding the user admin, whose
// ConfigMap writes go through funcs.
func loginTimeStore(t *testing.T, funcs interceptor.Funcs) datastore.DataStore {
	t.Helper()
	cli := interceptor.NewClient(fake.NewClientBuilder().WithScheme(common2.Scheme).Build(), funcs)
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	require.NoError(t, store.Add(context.Background(), &model.User{Name: "admin", UserRoles: []string{"admin"}}))
	return store
}

func TestASignInKeepsWhatChangedSinceTheUserWasRead(t *testing.T) {
	ctx := context.Background()
	store := loginTimeStore(t, interceptor.Funcs{})
	svc := &userServiceImpl{Store: store}

	signingIn := &model.User{Name: "admin"}
	require.NoError(t, store.Get(ctx, signingIn))
	ended := &model.User{Name: "admin"}
	require.NoError(t, store.Get(ctx, ended))
	ended.TokenGeneration++
	require.NoError(t, store.Put(ctx, ended), "another session signs out, ending every session")

	signingIn.SignIn = model.SignInPassword
	require.NoError(t, svc.UpdateUserLoginTime(ctx, signingIn))

	stored := &model.User{Name: "admin"}
	require.NoError(t, store.Get(ctx, stored))
	assert.Equal(t, int64(1), stored.TokenGeneration, "the sign-out stands")
	assert.False(t, stored.LastLoginTime.IsZero())
	assert.Equal(t, model.SignInPassword, stored.SignIn)
	assert.Equal(t, int64(1), signingIn.TokenGeneration, "the new session's tokens are at the stored generation")
}

func TestSignInsAtOnceAllSucceed(t *testing.T) {
	ctx := context.Background()
	raced := false
	store := loginTimeStore(t, interceptor.Funcs{
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if _, ok := obj.(*corev1.ConfigMap); ok && !raced {
				raced = true
				return apierrors.NewConflict(schema.GroupResource{Resource: "configmaps"}, obj.GetName(), nil)
			}
			return c.Update(ctx, obj, opts...)
		},
	})
	svc := &userServiceImpl{Store: store}
	user := &model.User{Name: "admin"}
	require.NoError(t, store.Get(ctx, user))
	require.NoError(t, svc.UpdateUserLoginTime(ctx, user), "a write that races another session's sign-in is tried again")
	assert.True(t, raced)
}
