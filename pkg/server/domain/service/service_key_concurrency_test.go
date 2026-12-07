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

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// A key rotated by two callers at once has one successor: the other caller
// is told it was rotated, so a leaked key rotated beside its holder shows.
func TestAKeyRotatedTwiceAtOnceHasOneSuccessor(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	old, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "portal", Scope: model.ServiceKeyScopePortal})
	require.NoError(t, err)

	const calls = 6
	errs := make([]error, calls)
	together(calls, func(i int) {
		_, errs[i] = svc.RotateServiceKey(ctx, old.ID)
	})
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		} else {
			assert.Equal(t, bcode.ErrServiceKeyRotated, err)
		}
	}
	assert.Equal(t, 1, succeeded)

	all, err := store.List(ctx, &model.ServiceKey{}, &datastore.ListOptions{})
	require.NoError(t, err)
	assert.Len(t, all, 2, "the old key, for its overlap, and its one successor")
}
