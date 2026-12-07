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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// renameFixture is application shop with component api of type webservice,
// which webservice-v2 replaces, with traits old-scaler and gateway.
func renameFixture(t *testing.T) (*applicationServiceImpl, *model.Application) {
	t.Helper()
	ctx := context.Background()
	v2 := &v1beta1.ComponentDefinition{ObjectMeta: metav1.ObjectMeta{Name: "webservice-v2", Namespace: "vela-system"}}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(v2).Build()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	app := &model.Application{Name: "shop"}
	properties, err := model.NewJSONStructByString(`{"image":"shop:1"}`)
	require.NoError(t, err)
	scale, err := model.NewJSONStructByString(`{"replicas":2}`)
	require.NoError(t, err)
	for _, e := range []datastore.Entity{
		app,
		&model.ApplicationComponent{AppPrimaryKey: "shop", Name: "api", Type: "webservice", Properties: properties,
			Traits: []model.ApplicationTrait{{Type: "old-scaler", Properties: scale}, {Type: "gateway"}}},
	} {
		require.NoError(t, store.Add(ctx, e))
	}
	return &applicationServiceImpl{Store: store, KubeClient: cli, ServerKubeClient: cli}, app
}

func storedComponent(t *testing.T, svc *applicationServiceImpl) *model.ApplicationComponent {
	t.Helper()
	component := &model.ApplicationComponent{AppPrimaryKey: "shop", Name: "api"}
	require.NoError(t, svc.Store.Get(context.Background(), component))
	return component
}

func TestUseTypeRenamesAComponent(t *testing.T) {
	ctx := context.Background()

	t.Run("the type is renamed and the properties kept as written", func(t *testing.T) {
		svc, app := renameFixture(t)
		to := "webservice-v2"
		_, err := svc.UpdateComponent(ctx, app, storedComponent(t, svc), apisv1.UpdateApplicationComponentRequest{UseType: &to})
		require.NoError(t, err)
		got := storedComponent(t, svc)
		assert.Equal(t, "webservice-v2", got.Type)
		assert.Equal(t, "shop:1", (*got.Properties)["image"])
	})

	t.Run("a type no definition is named for is refused", func(t *testing.T) {
		svc, app := renameFixture(t)
		to := "nothing"
		_, err := svc.UpdateComponent(ctx, app, storedComponent(t, svc), apisv1.UpdateApplicationComponentRequest{UseType: &to})
		assert.Equal(t, bcode.ErrComponentTypeNotSupport, err)
		assert.Equal(t, "webservice", storedComponent(t, svc).Type)
	})
}

func TestUseTypeRenamesATrait(t *testing.T) {
	ctx := context.Background()

	t.Run("the trait's type is renamed, with the properties sent", func(t *testing.T) {
		svc, app := renameFixture(t)
		got, err := svc.UpdateApplicationTrait(ctx, app, storedComponent(t, svc), "old-scaler",
			apisv1.UpdateApplicationTraitRequest{UseType: "scaler", Properties: `{"replicas":2}`})
		require.NoError(t, err)
		assert.Equal(t, "scaler", got.Type)
		traits := storedComponent(t, svc).Traits
		assert.Equal(t, "scaler", traits[0].Type)
		assert.Equal(t, float64(2), (*traits[0].Properties)["replicas"])
	})

	t.Run("a type another of the component's traits has is refused", func(t *testing.T) {
		svc, app := renameFixture(t)
		_, err := svc.UpdateApplicationTrait(ctx, app, storedComponent(t, svc), "old-scaler",
			apisv1.UpdateApplicationTraitRequest{UseType: "gateway", Properties: `{}`})
		assert.Equal(t, bcode.ErrTraitAlreadyExist, err)
		assert.Equal(t, "old-scaler", storedComponent(t, svc).Traits[0].Type)
	})
}
