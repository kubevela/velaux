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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	velatypes "github.com/oam-dev/kubevela/apis/types"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"
)

func TestEachInstallSignsSessionsWithAKeyOfItsOwn(t *testing.T) {
	ctx := context.Background()
	shared := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "velaux-token-signing-key", Namespace: velatypes.DefaultKubeVelaNS},
		Data:       map[string][]byte{tokenSigningKeyField: []byte("one-key-every-install-in-the-cluster-shared")},
	}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(shared).Build()

	eu, err := loadTokenSigningKey(ctx, cli, "", "q7wz4m2kcx9tbn5v")
	require.NoError(t, err)
	lone, err := loadTokenSigningKey(ctx, cli, "", "h2dk8sp6rjx4wfcl")
	require.NoError(t, err)
	assert.NotEqual(t, eu, lone, "a session one install signs is never another's")
	assert.NotEqual(t, string(shared.Data[tokenSigningKeyField]), eu, "the key every install shared is not taken up")

	again, err := loadTokenSigningKey(ctx, cli, "", "q7wz4m2kcx9tbn5v")
	require.NoError(t, err)
	assert.Equal(t, eu, again, "a restart keeps the install's key, and its sessions")

	secret := &corev1.Secret{}
	require.NoError(t, cli.Get(ctx, tokenSigningKeyName("", "q7wz4m2kcx9tbn5v"), secret))
	assert.Equal(t, "q7wz4m2kcx9tbn5v", secret.Annotations["velaux.oam.dev/install"], "named for the install it signs for")
}

func TestAPortalKeepsItsSigningKeyInItsOwnNamespace(t *testing.T) {
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	svc := systemInfoServiceImpl{KubeClient: cli, secretNamespace: "velaux-portal"}
	key, err := svc.loadSigningKey(ctx, "q7wz4m2kcx9tbn5v")
	require.NoError(t, err)

	name := tokenSigningKeyName("", "q7wz4m2kcx9tbn5v")
	assert.Equal(t, velatypes.DefaultKubeVelaNS, name.Namespace, "a hub's stays where it always was")
	name.Namespace = "velaux-portal"
	secret := &corev1.Secret{}
	require.NoError(t, cli.Get(ctx, name, secret), "a portal may read no Secret in vela-system it cannot name in advance")
	assert.Equal(t, key, string(secret.Data[tokenSigningKeyField]))
}
