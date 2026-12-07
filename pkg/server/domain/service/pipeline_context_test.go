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
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	wfTypesv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
	"github.com/kubevela/workflow/api/v1alpha1"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// A run's outputs are read with VelaUX's own client, which acts as the
// request's user, not with the workflow library's process-wide one.
func TestARunsContextIsReadAsTheRequestsUser(t *testing.T) {
	var readAs []interface{}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(&corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "workflow-build-1-context"},
		Data:       map[string]string{"vars": `image: "shop:1"`},
	}).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			readAs = append(readAs, ctx.Value(&apis.CtxKeyUser))
			return c.Get(ctx, key, obj, opts...)
		},
	}).Build()
	svc := pipelineRunServiceImpl{KubeClient: cli}
	run := apis.PipelineRun{
		PipelineRunBase: apis.PipelineRunBase{
			PipelineRunMeta: apis.PipelineRunMeta{PipelineRunName: "build-1"},
			Spec: v1alpha1.WorkflowRunSpec{WorkflowSpec: &wfTypesv1alpha1.WorkflowSpec{Steps: []wfTypesv1alpha1.WorkflowStep{{
				WorkflowStepBase: wfTypesv1alpha1.WorkflowStepBase{Name: "build", Outputs: wfTypesv1alpha1.StepOutputs{{Name: "image", ValueFrom: "output.image"}}},
			}}}},
		},
		Status: v1alpha1.WorkflowRunStatus{
			ContextBackend: &corev1.ObjectReference{Namespace: "shop", Name: "workflow-build-1-context"},
			Steps:          []v1alpha1.WorkflowStepStatus{{StepStatus: v1alpha1.StepStatus{Name: "build"}}},
		},
	}
	ctx := context.WithValue(context.Background(), &apis.CtxKeyUser, "fionnuala")

	out, err := svc.GetPipelineRunOutput(ctx, run, "")
	require.NoError(t, err)
	require.Len(t, out.StepOutputs, 1)
	require.Len(t, out.StepOutputs[0].Values, 1)
	assert.Equal(t, `"shop:1"`, out.StepOutputs[0].Values[0].Value)
	assert.Equal(t, []interface{}{"fionnuala"}, readAs)
}
