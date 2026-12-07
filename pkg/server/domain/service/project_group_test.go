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
	"testing"

	"github.com/stretchr/testify/assert"
	rbacv1 "k8s.io/api/rbac/v1"
)

func TestOnlyAGroupNamingAProjectStandsForOne(t *testing.T) {
	group := func(name string) rbacv1.Subject { return rbacv1.Subject{Kind: rbacv1.GroupKind, Name: name} }
	for _, tc := range []struct {
		subject rbacv1.Subject
		project string
		ok      bool
	}{
		{group("kubevela:project:shop"), "shop", true},
		{group("kubevela:project:"), "", false},
		{group("kubevela:client"), "", false},
		{rbacv1.Subject{Kind: rbacv1.UserKind, Name: "kubevela:project:shop"}, "", false},
	} {
		project, ok := projectOfGroup(tc.subject)
		assert.Equal(t, tc.ok, ok, tc.subject.Name)
		assert.Equal(t, tc.project, project, tc.subject.Name)
	}
}
