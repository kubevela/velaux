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

	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"
)

// TestSystemDefinitionsReadAsVelaUX: a project member holds no Kubernetes role
// in the system namespace, so its definitions are read as VelaUX.
func TestSystemDefinitionsReadAsVelaUX(t *testing.T) {
	ctx := context.Background()
	server := revisionsService(
		componentRevision("webapp", "v1", 1, "webapp"),
		revisionSchema("webapp", "image"),
	).KubeClient
	forbidden := func() error {
		return apierrors.NewForbidden(schema.GroupResource{}, "", nil)
	}
	member := fake.NewClientBuilder().WithScheme(common2.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return forbidden()
		},
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return forbidden()
		},
	}).Build()
	svc := &definitionServiceImpl{KubeClient: member, ServerKubeClient: server}

	_, err := svc.ListDefinitions(ctx, DefinitionQueryOption{Type: "component"})
	require.NoError(t, err, "list")
	_, err = svc.ListDefinitionRevisions(ctx, "webapp", "component")
	require.NoError(t, err, "revisions")
	_, err = svc.DetailDefinitionAt(ctx, "webapp", "component", "")
	require.NoError(t, err, "detail")
	_, err = svc.DefinitionCUE(ctx, "webapp", "component")
	require.NoError(t, err, "cue")
}
