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
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestTheLastAdminCannotBeShutOut(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "admin", model.SignInPassword, AdminRole)
	s.addUser(t, "dev", model.SignInPassword, "app-developer")
	get := func(name string) *model.User {
		u, err := s.users.GetUser(ctx, name)
		require.NoError(t, err)
		return u
	}
	noRoles := []string{"app-developer"}

	assert.Equal(t, bcode.ErrLastAdmin, s.users.DisableUser(ctx, get("admin")))
	assert.Equal(t, bcode.ErrLastAdmin, s.users.DeleteUser(ctx, "admin"))
	_, err := s.users.UpdateUser(ctx, get("admin"), apisv1.UpdateUserRequest{Roles: &noRoles})
	assert.Equal(t, bcode.ErrLastAdmin, err)
	assert.NoError(t, s.users.DisableUser(ctx, get("dev")), "anyone else can go")

	s.addUser(t, "dearbhail", model.SignInPassword, AdminRole)
	require.NoError(t, s.users.DisableUser(ctx, get("dearbhail")))
	assert.Equal(t, bcode.ErrLastAdmin, s.users.DisableUser(ctx, get("admin")), "a disabled admin cannot sign in")

	s.addUser(t, "iarlaith", "sso:github", AdminRole)
	require.NoError(t, s.users.DisableUser(ctx, get("admin")), "with another admin, one can go")
}

func TestWithPasswordSignInOffOnlySSOAdminsCount(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.addUser(t, "admin", model.SignInPassword, AdminRole)
	s.addUser(t, "iarlaith", "sso:github", AdminRole)
	s.inDexMode(t)
	_, err := s.sys.SetPasswordSignIn(ctx, false, false)
	require.NoError(t, err)

	iarlaith, err := s.users.GetUser(ctx, "iarlaith")
	require.NoError(t, err)
	assert.Equal(t, bcode.ErrLastAdmin, s.users.DisableUser(ctx, iarlaith), "the password admin cannot sign in now")
	admin, err := s.users.GetUser(ctx, "admin")
	require.NoError(t, err)
	assert.NoError(t, s.users.DisableUser(ctx, admin), "and can be shut down")
}
