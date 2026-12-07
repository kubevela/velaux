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
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/oam-dev/kubevela/apis/types"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func TestAServerIsBrandedFromTheConfigMapItIsGiven(t *testing.T) {
	ctx := context.Background()
	theirs := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: types.DefaultKubeVelaNS, Name: CustomisationConfigMapName},
		Data:       map[string]string{"pageTitle": "EU Hub"},
	}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(theirs).Build()
	svc := &customisationServiceImpl{KubeClient: cli, ConfigMapName: "velaux-portal-configuration"}

	got, err := svc.Get(ctx)
	require.NoError(t, err)
	assert.Empty(t, got.PageTitle, "the other server's branding is not this one's")
	assert.Equal(t, "velaux-portal-configuration", got.ConfigMap, "the page says where the branding is kept")

	_, err = svc.Update(ctx, apisv1.Customisation{PageTitle: "Global Portal"})
	require.NoError(t, err)
	got, err = svc.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, "Global Portal", got.PageTitle)

	cm := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: CustomisationConfigMapName}, cm))
	assert.Equal(t, "EU Hub", cm.Data["pageTitle"], "the other server's branding is left alone")
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: "velaux-portal-configuration"}, cm))
	assert.NotContains(t, cm.Data, "configMap", "where it is kept is never stored")
}
