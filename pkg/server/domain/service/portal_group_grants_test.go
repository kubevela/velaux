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
)

// grantToWriters grants a set reading definitions to the group writers, in project ("*" is every project).
func grantToWriters(t *testing.T, hub *portalTrustServiceImpl, project string) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, hub.Store.Add(ctx, &model.PermissionSet{Name: "writers-set", Rules: []model.PermissionRule{
		{Resources: []string{"project:{projectName}/application:*"}, Actions: []string{"update"}},
		{Resources: []string{"definition:*"}, Actions: []string{"apply"}},
	}}))
	require.NoError(t, hub.Store.Add(ctx, &model.PermissionSetGrant{ID: "g-" + project, Set: "writers-set",
		SubjectKind: model.GrantToGroup, SubjectName: "writers", Project: project}))
}

// groupsHubTaking is a hub that holds the portal's key and takes platform and project roles on its word as given.
func groupsHubTaking(t *testing.T, platform, project string) (*portalTrustServiceImpl, *portalIdentityServiceImpl) {
	t.Helper()
	portal, _, _ := identities(t, nil)
	pub, err := portal.PublicKey(context.Background())
	require.NoError(t, err)
	return trustSvc(t, apisv1.PortalTrust{PortalKey: pub, PortalRoles: platform, PortalProjectRoles: project}), portal
}

func TestAGroupGrantTakesThePortalsGroupsOnlyAsFarAsTheHubTakesItsWord(t *testing.T) {
	levels := []string{"", model.PortalRolesView, model.PortalRolesAll}
	for _, platform := range levels {
		for _, project := range levels {
			for _, in := range []string{"shop", model.AllProjects} {
				hub, portal := groupsHubTaking(t, platform, project)
				grantToWriters(t, hub, in)
				user, _, err := arrive(t, hub, portal, "writers")
				require.NoError(t, err)
				require.Contains(t, user.Groups, "writers", "the group is held all the same")

				// A grant in one project counts where the hub takes every project role on the portal's word; a grant
				// in every project applies on the platform too, so it counts only where the hub takes both whole.
				takes := project == model.PortalRolesAll && (in != model.AllProjects || platform == model.PortalRolesAll)
				perms, err := grantedPermissions(context.Background(), hub.Store, user, "shop", true)
				require.NoError(t, err)
				assert.Equal(t, takes, len(perms) > 0, "platform %q, project %q, grant in %q", platform, project, in)
			}
		}
	}
}

func TestAGroupGrantTakesTheHubsOwnSCIMGroups(t *testing.T) {
	ctx := context.Background()
	hub, portal := scimHub(t, "")
	grantToWriters(t, hub, "shop")
	user, _, err := arrive(t, hub, portal, "writers")
	require.NoError(t, err)
	require.NoError(t, hub.Store.Add(ctx, &model.ScimGroup{ID: "w", DisplayName: "writers", Members: []string{user.Name}}))

	perms, err := grantedPermissions(ctx, hub.Store, user, "shop", true)
	require.NoError(t, err)
	assert.NotEmpty(t, perms, "a group the hub's own SCIM directory put the person in is the hub's word")
}

func TestAGroupGrantTakesTheGroupsAPersonSignedInWith(t *testing.T) {
	ctx := context.Background()
	hub, _ := scimHub(t, "")
	grantToWriters(t, hub, "shop")
	user := &model.User{Name: "aoife", Email: "aoife@example.com"}
	user.SetSignInGroups([]string{"writers"})

	perms, err := grantedPermissions(ctx, hub.Store, user, "shop", true)
	require.NoError(t, err)
	assert.NotEmpty(t, perms)
}
