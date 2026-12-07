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

package query

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/pkg/oam"
)

// lastApplied are the annotations that hold a copy of an object as last written,
// a Secret's data included.
var lastApplied = []string{oam.AnnotationLastAppliedConfig, corev1.LastAppliedConfigAnnotation}

// hideSecretValues wraps a view's client so every Secret it reads keeps its keys
// and loses their values: a view's result goes to the browser, and no VelaUX page
// shows what a Secret holds.
func hideSecretValues(base client.Client) client.Client {
	return &secretValues{Client: base}
}

type secretValues struct {
	client.Client
}

func (s *secretValues) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if err := s.Client.Get(ctx, key, obj, opts...); err != nil {
		return err
	}
	hideValues(obj)
	return nil
}

func (s *secretValues) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if err := s.Client.List(ctx, list, opts...); err != nil {
		return err
	}
	return meta.EachListItem(list, func(o runtime.Object) error {
		if obj, ok := o.(client.Object); ok {
			hideValues(obj)
		}
		return nil
	})
}

// hideValues empties the values of obj's data and stringData and drops its
// last-applied annotations, if obj is a Secret.
func hideValues(obj client.Object) {
	switch o := obj.(type) {
	case *corev1.Secret:
		for k := range o.Data {
			o.Data[k] = nil
		}
		for k := range o.StringData {
			o.StringData[k] = ""
		}
	case *unstructured.Unstructured:
		if o.GetAPIVersion() != "v1" || o.GetKind() != "Secret" {
			return
		}
		for _, field := range []string{"data", "stringData"} {
			if m, ok := o.Object[field].(map[string]interface{}); ok {
				for k := range m {
					m[k] = ""
				}
			}
		}
	default:
		return
	}
	if a := obj.GetAnnotations(); a != nil {
		for _, k := range lastApplied {
			delete(a, k)
		}
		obj.SetAnnotations(a)
	}
}
