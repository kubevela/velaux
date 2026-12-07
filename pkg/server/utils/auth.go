/*
Copyright 2022 The KubeVela Authors.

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

package utils

import (
	"context"
	"net/http"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apiserver/pkg/authentication/user"
	"k8s.io/apiserver/pkg/endpoints/request"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/pkg/auth"

	"github.com/kubevela/velaux/pkg/features"
	"github.com/kubevela/velaux/pkg/server/domain/model"
)

// KubeVelaProjectGroupPrefix the prefix kubevela project
const KubeVelaProjectGroupPrefix = "kubevela:project:"

// KubeVelaProjectReadGroupPrefix the prefix kubevela project group that only has the read permissions
const KubeVelaProjectReadGroupPrefix = "kubevela:project-ro:"

// KubeVelaAdminGroupPrefix the prefix kubevela admin
const KubeVelaAdminGroupPrefix = "kubevela:admin:"

// TemplateReaderGroup This group includes the permission that read the ConfigMap in the vela-system namespace.
const TemplateReaderGroup = "template-reader"

// UXDefaultGroup is the group VelaUX acts in to bind its own groups on the hub, when its
// admin group is refused there: an install that the velaux addon bound only this group on.
const UXDefaultGroup = "kubevela:ux"

// UXAdminGroup is the group a platform admin's calls are made in.
const UXAdminGroup = "kubevela:ux:admin"

// UXReaderGroup is the group a non-admin's calls outside a project are made in.
const UXReaderGroup = "kubevela:ux:reader"

// UXRoleGroupPrefix names a group per platform role, which a non-admin's calls outside a
// project are also made in, for the cluster's admin to bind what that role may write.
const UXRoleGroupPrefix = "kubevela:ux:role:"

// ContextWithUserInfo puts the user to impersonate on ctx. A call with no user is VelaUX's own
// and is made as its ServiceAccount. A platform admin's calls are made as an admin, except in a
// project while EnableAdminImpersonation is off; a project call is held to the project; any
// other call reads, plus whatever the cluster binds to the user's platform roles.
func ContextWithUserInfo(ctx context.Context) context.Context {
	if !features.APIServerFeatureGate.Enabled(features.APIServerEnableImpersonation) {
		return ctx
	}
	if old, _ := ctx.Value(asUXDefaultGroupKey).(bool); old {
		return request.WithUser(ctx, &user.DefaultInfo{Name: UXServerUser, Groups: []string{UXDefaultGroup}})
	}
	if admin, _ := ctx.Value(asVelaUXAdminKey).(bool); admin {
		return request.WithUser(ctx, &user.DefaultInfo{Name: UXServerUser, Groups: []string{UXAdminGroup}})
	}
	username, ok := UsernameFrom(ctx)
	if !ok || username == "" {
		return request.WithUser(ctx, nil)
	}
	userInfo := &user.DefaultInfo{Name: username}
	roles, _ := UserRoleFrom(ctx)
	admin := false
	for _, role := range roles {
		admin = admin || role == model.RoleAdmin
	}
	project, _ := ProjectFrom(ctx)
	switch {
	case admin && (project == "" || features.APIServerFeatureGate.Enabled(features.APIServerEnableAdminImpersonation)):
		userInfo.Groups = []string{UXAdminGroup}
	case project != "":
		userInfo.Groups = []string{KubeVelaProjectGroupPrefix + project, auth.KubeVelaClientGroup}
	default:
		userInfo.Groups = []string{UXReaderGroup}
		for _, role := range roles {
			userInfo.Groups = append(userInfo.Groups, UXRoleGroupPrefix+role)
		}
	}
	return request.WithUser(ctx, userInfo)
}

// SetUsernameAndProjectInRequestContext records the requesting user on the request context, as
// the user to impersonate, so clients built from the raw kubeConfig act as that user too.
func SetUsernameAndProjectInRequestContext(req *http.Request, userName string, projectName string, userRole []string) {
	ctx := req.Context()
	ctx = WithUsername(ctx, userName)
	ctx = WithProject(ctx, projectName)
	ctx = WithUserRole(ctx, userRole)
	ctx = ContextWithUserInfo(ctx)
	*req = *req.WithContext(ctx)
}

// NewAuthClient will carry UserInfo for mutating requests automatically
func NewAuthClient(cli client.Client) client.Client {
	return &authClient{Client: cli}
}

type authClient struct {
	client.Client
}

// Status .
func (c *authClient) Status() client.StatusWriter {
	return &authAppStatusClient{StatusWriter: c.Client.Status()}
}

// Get .
func (c *authClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.Client.Get(ctx, key, obj, opts...)
}

// List .
func (c *authClient) List(ctx context.Context, obj client.ObjectList, opts ...client.ListOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.Client.List(ctx, obj, opts...)
}

// Create .
func (c *authClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.Client.Create(ctx, obj, opts...)
}

// Delete .
func (c *authClient) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.Client.Delete(ctx, obj, opts...)
}

// Update .
func (c *authClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	ctx = ContextWithUserInfo(ctx)

	return c.Client.Update(ctx, obj, opts...)
}

// Patch .
func (c *authClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.Client.Patch(ctx, obj, patch, opts...)
}

// DeleteAllOf .
func (c *authClient) DeleteAllOf(ctx context.Context, obj client.Object, opts ...client.DeleteAllOfOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.Client.DeleteAllOf(ctx, obj, opts...)
}

// Apply .
func (c *authClient) Apply(ctx context.Context, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.Client.Apply(ctx, obj, opts...)
}

type authAppStatusClient struct {
	client.StatusWriter
}

// Update .
func (c *authAppStatusClient) Update(ctx context.Context, obj client.Object, opts ...client.SubResourceUpdateOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.StatusWriter.Update(ctx, obj, opts...)
}

// Patch .
func (c *authAppStatusClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.StatusWriter.Patch(ctx, obj, patch, opts...)
}

// Apply .
func (c *authAppStatusClient) Apply(ctx context.Context, obj runtime.ApplyConfiguration, opts ...client.SubResourceApplyOption) error {
	ctx = ContextWithUserInfo(ctx)
	return c.StatusWriter.Apply(ctx, obj, opts...)
}

// UXTriggerUserPrefix names the user an application trigger acts as, in its application's project.
const UXTriggerUserPrefix = "kubevela:ux:trigger:"

// UXServerUser is the user VelaUX's own grants and namespaces are written as.
const UXServerUser = "kubevela:ux:server"

// AsVelaUXAdmin marks ctx for the grants and namespaces VelaUX writes for an action it has already
// authorised, which are made as UXServerUser in UXAdminGroup whoever asked.
func AsVelaUXAdmin(ctx context.Context) context.Context {
	return context.WithValue(ctx, asVelaUXAdminKey, true)
}

// AsUXDefaultGroup marks ctx to act in UXDefaultGroup, the one group an install from before
// UXAdminGroup existed has bound.
func AsUXDefaultGroup(ctx context.Context) context.Context {
	return context.WithValue(ctx, asUXDefaultGroupKey, true)
}
