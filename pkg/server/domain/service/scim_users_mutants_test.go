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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// mutProjects records who is added to which project.
type mutProjects struct {
	ProjectService
	added map[string][]string
}

func (m *mutProjects) AddProjectUser(_ context.Context, project string, req apisv1.AddProjectUserRequest) (*apisv1.ProjectUserBase, error) {
	m.added[project] = append(m.added[project], req.UserName)
	return &apisv1.ProjectUserBase{}, nil
}

func TestAFilterValueMayHoldAnEscapedQuote(t *testing.T) {
	attr, value, err := parseScimFilter(`userName eq "o\"neill@example.com"`)
	require.NoError(t, err)
	assert.Equal(t, "username", attr)
	assert.Equal(t, `o"neill@example.com`, value)
}

func TestTheEmailSignInMatchesIsThePrimaryOne(t *testing.T) {
	assert.Equal(t, "main@example.com", emailOf(apisv1.ScimUser{UserName: "aoife", Emails: []apisv1.ScimEmail{
		{Value: "other@example.com"},
		{Value: "main@example.com", Primary: true},
	}}))
	assert.Equal(t, "other@example.com", emailOf(apisv1.ScimUser{UserName: "aoife", Emails: []apisv1.ScimEmail{
		{Value: "other@example.com"},
		{Primary: true},
	}}), "a primary with no address is passed over")
}

func TestAProvisionedUserJoinsTheDefaultProjects(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	projects := &mutProjects{added: map[string][]string{}}
	svc.ProjectService = projects
	info, err := svc.SystemInfoService.Get(ctx)
	require.NoError(t, err)
	info.DexUserDefaultProjects = []model.ProjectRef{{Name: "shop", Roles: []string{"app-developer"}}}
	require.NoError(t, store.Put(ctx, info))

	created, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	assert.Equal(t, []string{created.ID}, projects.added["shop"])
}

func TestAUserNotProvisionedJoinsNoProject(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	projects := &mutProjects{added: map[string][]string{}}
	svc.ProjectService = projects
	info, err := svc.SystemInfoService.Get(ctx)
	require.NoError(t, err)
	info.DexUserDefaultProjects = []model.ProjectRef{{Name: "shop", Roles: []string{"app-developer"}}}
	require.NoError(t, store.Put(ctx, info))

	svc.Store = &userWritesFail{DataStore: store}
	_, err = svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.Error(t, err)
	assert.Empty(t, projects.added["shop"], "a user that was never stored is added to no project")
}

// userWritesFail is a store that refuses to add or put a user.
type userWritesFail struct {
	datastore.DataStore
}

func (s *userWritesFail) Add(ctx context.Context, entity datastore.Entity) error {
	if _, ok := entity.(*model.User); ok {
		return errors.New("store unavailable")
	}
	return s.DataStore.Add(ctx, entity)
}

func (s *userWritesFail) Put(ctx context.Context, entity datastore.Entity) error {
	if _, ok := entity.(*model.User); ok {
		return errors.New("store unavailable")
	}
	return s.DataStore.Put(ctx, entity)
}

func TestAReplacedUserKeepsAnEmail(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	created, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	in := scimUserFrom(t, oktaCreate)
	in.UserName, in.Emails = "kilgore", nil
	_, err = svc.ReplaceUser(ctx, created.ID, in)
	status, kind := scimStatus(err)
	assert.Equal(t, 400, status)
	assert.Equal(t, "invalidValue", kind)
	assert.Equal(t, "kilgore.trout@example.com", storedUser(t, store, created.ID).Email)
}

func TestAPatchWithNoPathAppliesEveryAttribute(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	created, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	_, err = svc.PatchUser(ctx, created.ID, scimPatchFrom(t, `{"Operations":[{"op":"replace","value":{"title":"Author","displayName":"K. Trout","externalId":"00u9"}}]}`))
	require.NoError(t, err)
	u := storedUser(t, store, created.ID)
	assert.Equal(t, "K. Trout", u.Alias)
	assert.Equal(t, "00u9", u.ExternalID)

	_, err = svc.PatchUser(ctx, created.ID, scimPatchFrom(t, `{"Operations":[{"op":"replace","value":{"active":"perhaps"}}]}`))
	status, _ := scimStatus(err)
	assert.Equal(t, 400, status, "an attribute it cannot read fails the patch")
	assert.False(t, storedUser(t, store, created.ID).Disabled)
}

func TestTheLastAdminIsNotDeleted(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	kilgore, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	u := storedUser(t, store, kilgore.ID)
	u.UserRoles = []string{model.RoleAdmin}
	u.Password = "set"
	require.NoError(t, store.Put(ctx, u))

	status, kind := scimStatus(svc.DeleteUser(ctx, kilgore.ID))
	assert.Equal(t, 400, status)
	assert.Equal(t, "mutability", kind)
	u = storedUser(t, store, kilgore.ID)
	assert.False(t, u.ScimDeleted)
	assert.False(t, u.Disabled)
}
