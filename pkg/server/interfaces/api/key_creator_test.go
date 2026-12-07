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

package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// A personal or service key's call carries who made it, so each check holds
// the call to them too.
func TestAServiceKeysCallCarriesItsCreator(t *testing.T) {
	for _, c := range []struct {
		key  model.ServiceKey
		user string
		want string
	}{
		{model.ServiceKey{ID: "k1", Scope: model.ServiceKeyScopeService, Creator: "eliot", Account: "deployer"}, "deployer", "eliot"},
		{model.ServiceKey{ID: "k2", Scope: model.ServiceKeyScopePersonal, Creator: "eliot"}, "eliot", "eliot"},
	} {
		req := httptest.NewRequest("GET", "/api/v1/applications", nil)
		assert.True(t, limitedKeyCheck(req, httptest.NewRecorder(), &c.key, c.user))
		assert.Equal(t, c.want, service.KeyCreatorFrom(req.Context()), c.key.Scope)
	}
}

// rbacAnswer is an RBAC service that answers every Allows with allowed, and
// notes what it was asked.
type rbacAnswer struct {
	service.RBACService
	allowed bool
	asked   []string
}

func (r *rbacAnswer) Allows(_ context.Context, resource string, _ func(string) string, actions ...string) (bool, error) {
	r.asked = append(r.asked, resource+":"+strings.Join(actions, ","))
	return r.allowed, nil
}

// A portal key acts for whoever the portal proves, so making one takes the
// right to set the portal trust, not only to make keys.
func TestMakingAPortalKeyNeedsThePortalTrust(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		rbac := &rbacAnswer{allowed: allowed}
		err := portalKeyAllowed(context.Background(), rbac, model.ServiceKeyScopePortal)
		assert.Equal(t, []string{"portalTrust:update"}, rbac.asked)
		if allowed {
			assert.NoError(t, err)
		} else {
			assert.Equal(t, bcode.ErrForbidden, err)
		}
	}
	rbac := &rbacAnswer{}
	assert.NoError(t, portalKeyAllowed(context.Background(), rbac, model.ServiceKeyScopePersonal))
	assert.Empty(t, rbac.asked, "a personal key is held to its maker anyway")
}
