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
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func velaCore(labels map[string]string, image string) *appsv1.Deployment {
	l := map[string]string{"controller.oam.dev/name": "vela-core"}
	for k, v := range labels {
		l[k] = v
	}
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "kubevela-vela-core", Namespace: "vela-system", Labels: l},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "kubevela", Image: image}},
		}}},
	}
}

// featureGates is the ConfigMap the controller publishes its gates in, as
// published by KubeVela version.
func featureGates(version string) *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "kubevela-feature-gates", Namespace: "vela-system",
		Annotations: map[string]string{"core.oam.dev/kubevela-version": version},
	}}
}

func TestKubeVelaVersion(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	cases := map[string]struct {
		objs  []*appsv1.Deployment
		gates *corev1.ConfigMap
		want  string
	}{
		"the version the controller published with its feature gates": {
			objs:  []*appsv1.Deployment{velaCore(map[string]string{"app.kubernetes.io/version": "0.1.0"}, "vela-core-test:3f2a1c")},
			gates: featureGates("v1.12.0-alpha.3"),
			want:  "1.12.0-alpha.3",
		},
		"the label, when the published version is not one": {
			objs:  []*appsv1.Deployment{velaCore(map[string]string{"app.kubernetes.io/version": "1.11.2"}, "oamdev/vela-core:v1.11.2")},
			gates: featureGates("UNKNOWN"),
			want:  "1.11.2",
		},
		"the image tag, over a development chart's 0.1.0 label": {
			objs: []*appsv1.Deployment{velaCore(map[string]string{"app.kubernetes.io/version": "0.1.0"}, "oamdev/vela-core:v1.11.2")},
			want: "1.11.2",
		},
		"the development chart's label, when nothing else says": {
			objs: []*appsv1.Deployment{velaCore(map[string]string{"app.kubernetes.io/version": "0.1.0"}, "vela-core-test:3f2a1c")},
			want: "0.1.0",
		},
		"the chart's version label": {
			objs: []*appsv1.Deployment{velaCore(map[string]string{"app.kubernetes.io/version": "1.12.0-alpha.2"}, "oamdev/vela-core:v1.12.0-alpha.2")},
			want: "1.12.0-alpha.2",
		},
		"the image tag, with no label": {
			objs: []*appsv1.Deployment{velaCore(nil, "registry.example.com/oamdev/vela-core:v1.11.2")},
			want: "1.11.2",
		},
		"nothing, for an image pinned by digest alone": {
			objs: []*appsv1.Deployment{velaCore(nil, "oamdev/vela-core@sha256:abc")},
			want: "",
		},
		"the tag of an image pinned by tag and digest": {
			objs: []*appsv1.Deployment{velaCore(nil, "oamdev/vela-core:v1.11.2@sha256:abc")},
			want: "1.11.2",
		},
		"the kubevela container's tag, beside a sidecar": {
			objs: []*appsv1.Deployment{{
				ObjectMeta: metav1.ObjectMeta{Name: "kubevela-vela-core", Namespace: "vela-system", Labels: map[string]string{"controller.oam.dev/name": "vela-core"}},
				Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{
					{Name: "istio-proxy", Image: "istio/proxyv2:1.20.0"},
					{Name: "kubevela", Image: "oamdev/vela-core:v1.11.2"},
				}}}},
			}},
			want: "1.11.2",
		},
		"the Deployment by name, from a chart before the controller label": {
			objs: []*appsv1.Deployment{{
				ObjectMeta: metav1.ObjectMeta{Name: "kubevela-vela-core", Namespace: "vela-system"},
				Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{
					{Name: "kubevela", Image: "oamdev/vela-core:v1.10.10"},
				}}}},
			}},
			want: "1.10.10",
		},
		"nothing, with no controller": {want: ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			b := fake.NewClientBuilder().WithScheme(scheme)
			for _, o := range c.objs {
				b = b.WithObjects(o)
			}
			if c.gates != nil {
				b = b.WithObjects(c.gates)
			}
			assert.Equal(t, c.want, kubeVelaVersion(context.Background(), b.Build(), "vela-system"))
		})
	}
}

func TestTheKubeVelaVersionIsReusedForTheSameClusterOnly(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme)
	ctx := context.Background()
	old := fake.NewClientBuilder().WithScheme(scheme).WithObjects(velaCore(nil, "oamdev/vela-core:v1.10.10")).Build()
	updated := fake.NewClientBuilder().WithScheme(scheme).WithObjects(velaCore(nil, "oamdev/vela-core:v1.12.0")).Build()
	assert.Equal(t, "1.10.10", cachedKubeVelaVersion(ctx, old, "vela-system"))
	assert.Equal(t, "1.12.0", cachedKubeVelaVersion(ctx, updated, "vela-system"), "another cluster's client is read, not given the last answer")
}
