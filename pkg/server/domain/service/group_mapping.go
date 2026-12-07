/*
Copyright 2024 The KubeVela Authors.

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
	"slices"

	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	velatypes "github.com/oam-dev/kubevela/apis/types"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const (
	// GroupMappingConfigMapName is the ConfigMap holding the group mappings
	// unless the server is given another.
	GroupMappingConfigMapName = "velaux-rbac-cm"
	// GroupMappingConfigMapKey is the data key within the ConfigMap
	GroupMappingConfigMapKey = "groups"
	// GroupPlatformRolesConfigMapKey is the data key mapping each group to the
	// platform roles its members hold. The install owns it; the UI writes only
	// GroupMappingConfigMapKey.
	GroupPlatformRolesConfigMapKey = "platformRoles"
)

// GroupMappingService manages OIDC group-to-project/role mappings via a Kubernetes ConfigMap.
type GroupMappingService interface {
	// GetGroupMappings retrieves the current group mapping configuration from the ConfigMap.
	GetGroupMappings(ctx context.Context) (*apisv1.GroupMappingResponse, error)
	// UpdateGroupMappings writes the group mapping configuration to the ConfigMap.
	UpdateGroupMappings(ctx context.Context, req apisv1.UpdateGroupMappingRequest) (*apisv1.GroupMappingResponse, error)
	// SyncUserGroupMappings gives a user the project roles their groups grant
	// now, taking away those an earlier sync gave that no group grants any
	// more; roles given by hand stay. A membership left with no roles ends.
	SyncUserGroupMappings(ctx context.Context, userName string, oidcGroups []string) error
	// SyncPortalUserGroupMappings is SyncUserGroupMappings for a user the
	// Global Portal sends: a role only groups outside signedIn grant is given
	// only where takes allows it.
	SyncPortalUserGroupMappings(ctx context.Context, userName string, groups, signedIn []string, takes func(project, role string) bool) error
	// PlatformRolesFor is the platform roles groups grant, and whether the
	// mapping names any platform roles at all.
	PlatformRolesFor(ctx context.Context, groups []string) ([]string, bool, error)
	// Init ensures the group mapping ConfigMap exists.
	Init(ctx context.Context) error
}

type groupMappingServiceImpl struct {
	Store      datastore.DataStore `inject:"datastore"`
	KubeClient client.Client       `inject:"kubeClient"`
	// ConfigMapName is the ConfigMap in vela-system this server keeps its
	// mappings in; empty is GroupMappingConfigMapName.
	ConfigMapName string
	// PlatformRolesConfigMap, when set, is the ConfigMap in vela-system the
	// install keeps the platform roles groups grant in, under the platformRoles
	// key; empty reads that key from ConfigMapName.
	PlatformRolesConfigMap string
}

// NewGroupMappingService creates a GroupMappingService keeping its mappings
// in the ConfigMap named.
func NewGroupMappingService(configMapName, platformRolesConfigMap string) GroupMappingService {
	return &groupMappingServiceImpl{ConfigMapName: configMapName, PlatformRolesConfigMap: platformRolesConfigMap}
}

func (g *groupMappingServiceImpl) name() string {
	if g.ConfigMapName == "" {
		return GroupMappingConfigMapName
	}
	return g.ConfigMapName
}

func (g *groupMappingServiceImpl) Init(ctx context.Context) error {
	cm := &corev1.ConfigMap{}
	if err := g.KubeClient.Get(ctx, types.NamespacedName{
		Name:      g.name(),
		Namespace: velatypes.DefaultKubeVelaNS,
	}, cm); err != nil {
		if kerrors.IsNotFound(err) {
			// Create the ConfigMap with empty data
			cm = &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      g.name(),
					Namespace: velatypes.DefaultKubeVelaNS,
				},
				Data: map[string]string{
					GroupMappingConfigMapKey: "{}",
				},
			}
			if err := g.KubeClient.Create(ctx, cm); err != nil {
				if !kerrors.IsAlreadyExists(err) {
					return err
				}
			}
			klog.Infof("Created ConfigMap %s with empty group mappings", g.name())
			return nil
		}
		return err
	}
	klog.Infof("ConfigMap %s already exists", g.name())
	return nil
}

func (g *groupMappingServiceImpl) GetGroupMappings(ctx context.Context) (*apisv1.GroupMappingResponse, error) {
	mapping, err := g.readConfigMap(ctx)
	if err != nil {
		return nil, err
	}
	return convertMappingToResponse(mapping), nil
}

func (g *groupMappingServiceImpl) UpdateGroupMappings(ctx context.Context, req apisv1.UpdateGroupMappingRequest) (*apisv1.GroupMappingResponse, error) {
	// Validate that all referenced projects and roles exist
	if err := g.validateMappings(ctx, req.Groups); err != nil {
		return nil, err
	}

	// Build the model
	mapping := &model.GroupRoleMapping{
		Groups: make(map[string][]model.GroupProjectRole),
	}
	for group, roles := range req.Groups {
		for _, r := range roles {
			mapping.Groups[group] = append(mapping.Groups[group], model.GroupProjectRole{
				Project: r.Project,
				Role:    r.Role,
			})
		}
	}

	// Marshal to YAML
	data, err := yaml.Marshal(mapping)
	if err != nil {
		return nil, bcode.ErrGroupMappingInvalidConfig
	}

	// Get or create the ConfigMap
	cm := &corev1.ConfigMap{}
	if err := g.KubeClient.Get(ctx, types.NamespacedName{
		Name:      g.name(),
		Namespace: velatypes.DefaultKubeVelaNS,
	}, cm); err != nil {
		if kerrors.IsNotFound(err) {
			cm = &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      g.name(),
					Namespace: velatypes.DefaultKubeVelaNS,
				},
				Data: map[string]string{
					GroupMappingConfigMapKey: string(data),
				},
			}
			if err := g.KubeClient.Create(ctx, cm); err != nil {
				return nil, err
			}
			return convertMappingToResponse(mapping), nil
		}
		return nil, err
	}

	// Update existing ConfigMap
	if cm.Data == nil {
		cm.Data = make(map[string]string)
	}
	cm.Data[GroupMappingConfigMapKey] = string(data)
	if err := g.KubeClient.Update(ctx, cm); err != nil {
		return nil, err
	}

	return convertMappingToResponse(mapping), nil
}

func (g *groupMappingServiceImpl) SyncUserGroupMappings(ctx context.Context, userName string, oidcGroups []string) error {
	return g.syncGroupMappings(ctx, userName, oidcGroups, nil, nil)
}

func (g *groupMappingServiceImpl) SyncPortalUserGroupMappings(ctx context.Context, userName string, groups, signedIn []string, takes func(project, role string) bool) error {
	return g.syncGroupMappings(ctx, userName, groups, signedIn, takes)
}

// syncGroupMappings gives userName the project roles groups grant, each only
// where takes allows it unless a group in signedIn grants it; nil takes
// allows every role.
func (g *groupMappingServiceImpl) syncGroupMappings(ctx context.Context, userName string, oidcGroups, signedIn []string, takes func(project, role string) bool) error {
	// project -> roles the user's groups grant there
	granted := map[string][]string{}
	if len(oidcGroups) > 0 {
		mapping, err := g.readConfigMap(ctx)
		if errors.Is(err, bcode.ErrGroupMappingConfigNotFound) {
			klog.V(4).Infof("ConfigMap %s not found, skipping group mapping sync", g.name())
			return nil
		}
		if err != nil {
			return err
		}
		for _, group := range oidcGroups {
			for _, pr := range mapping.Groups[group] {
				if takes != nil && !slices.Contains(signedIn, group) && !takes(pr.Project, pr.Role) {
					klog.Infof("user %q not given role %s in project %s through group %s: only the portal's word grants it", userName, pr.Role, pr.Project, group)
					continue
				}
				if !slices.Contains(granted[pr.Project], pr.Role) {
					granted[pr.Project] = append(granted[pr.Project], pr.Role)
				}
			}
		}
	}

	members, err := g.Store.List(ctx, &model.ProjectUser{Username: userName}, nil)
	if err != nil {
		return err
	}
	have := map[string]*model.ProjectUser{}
	for _, m := range members {
		pu := m.(*model.ProjectUser)
		have[pu.ProjectName] = pu
	}
	for projectName := range granted {
		if have[projectName] != nil {
			continue
		}
		if err := g.Store.Get(ctx, &model.Project{Name: projectName}); err != nil {
			if errors.Is(err, datastore.ErrRecordNotExist) {
				klog.Warningf("group mapping references non-existent project %q, skipping", projectName)
				continue
			}
			return err
		}
		pu := &model.ProjectUser{Username: userName, ProjectName: projectName}
		roles, fromGroups := groupProjectRoles(pu, granted[projectName])
		pu.UserRoles, pu.GroupRoles = roles, fromGroups
		if err := g.Store.Add(ctx, pu); err != nil {
			klog.Errorf("failed to create project user %s in project %s: %s", userName, projectName, err.Error())
			continue
		}
		klog.Infof("created project user %s in project %s with roles %v via group mapping", userName, projectName, roles)
	}
	for projectName, pu := range have {
		roles, fromGroups := groupProjectRoles(pu, granted[projectName])
		switch {
		case len(roles) == 0:
			if err := g.Store.Delete(ctx, pu); err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
				klog.Errorf("failed to remove project user %s from project %s: %s", userName, projectName, err.Error())
				continue
			}
			klog.Infof("removed project user %s from project %s: their groups no longer grant a role there", userName, projectName)
		case !rolesEqual(pu.UserRoles, roles) || !rolesEqual(pu.GroupRoles, fromGroups):
			pu.UserRoles, pu.GroupRoles = roles, fromGroups
			if err := g.Store.Put(ctx, pu); err != nil {
				klog.Errorf("failed to update project user %s in project %s: %s", userName, projectName, err.Error())
				continue
			}
			klog.Infof("updated project user %s in project %s with roles %v via group mapping", userName, projectName, roles)
		}
	}
	return nil
}

// groupProjectRoles is the roles pu holds once the user's groups grant
// granted in its project, and which of those came from groups: roles an
// earlier sync gave are replaced, roles given by hand stay.
func groupProjectRoles(pu *model.ProjectUser, granted []string) (roles, fromGroups []string) {
	for _, role := range pu.UserRoles {
		if !slices.Contains(pu.GroupRoles, role) {
			roles = append(roles, role)
		}
	}
	for _, role := range granted {
		if !slices.Contains(roles, role) {
			roles = append(roles, role)
			fromGroups = append(fromGroups, role)
		}
	}
	return roles, fromGroups
}

// PlatformRolesFor is the platform roles groups grant, and whether any are
// declared at all.
func (g *groupMappingServiceImpl) PlatformRolesFor(ctx context.Context, groups []string) ([]string, bool, error) {
	name := g.PlatformRolesConfigMap
	if name == "" {
		name = g.name()
	}
	cm := &corev1.ConfigMap{}
	err := g.KubeClient.Get(ctx, types.NamespacedName{Name: name, Namespace: velatypes.DefaultKubeVelaNS}, cm)
	if kerrors.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	data, ok := cm.Data[GroupPlatformRolesConfigMapKey]
	if !ok {
		return nil, false, nil
	}
	var mapping map[string][]string
	if err := yaml.Unmarshal([]byte(data), &mapping); err != nil {
		klog.Errorf("failed to parse %s in %s: %s", GroupPlatformRolesConfigMapKey, name, err.Error())
		return nil, false, bcode.ErrGroupMappingInvalidConfig
	}
	var roles []string
	for _, group := range groups {
		for _, role := range mapping[group] {
			if !slices.Contains(roles, role) {
				roles = append(roles, role)
			}
		}
	}
	return roles, true, nil
}

// syncGroupPlatformRoles gives user the platform roles their groups grant now,
// taking away only roles an earlier sync gave them; roles given by hand stay.
func syncGroupPlatformRoles(user *model.User, granted []string) {
	roles, fromGroups := groupPlatformRoles(user, granted)
	for _, role := range user.GroupPlatformRoles {
		if !slices.Contains(fromGroups, role) {
			klog.Infof("user %s no longer holds platform role %s through their groups", user.Name, role)
		}
	}
	user.UserRoles, user.GroupPlatformRoles = roles, fromGroups
}

// groupPlatformRoles is the platform roles user holds once their groups grant
// granted, and which of those came from groups.
func groupPlatformRoles(user *model.User, granted []string) (roles, fromGroups []string) {
	var byHand []string
	for _, role := range user.UserRoles {
		if !slices.Contains(user.GroupPlatformRoles, role) {
			byHand = append(byHand, role)
		}
	}
	roles = byHand
	for _, role := range granted {
		if !slices.Contains(byHand, role) {
			roles = append(roles, role)
			fromGroups = append(fromGroups, role)
		}
	}
	return roles, fromGroups
}

func (g *groupMappingServiceImpl) readConfigMap(ctx context.Context) (*model.GroupRoleMapping, error) {
	cm := &corev1.ConfigMap{}
	if err := g.KubeClient.Get(ctx, types.NamespacedName{
		Name:      g.name(),
		Namespace: velatypes.DefaultKubeVelaNS,
	}, cm); err != nil {
		if kerrors.IsNotFound(err) {
			return nil, bcode.ErrGroupMappingConfigNotFound
		}
		return nil, err
	}

	mapping := &model.GroupRoleMapping{
		Groups: make(map[string][]model.GroupProjectRole),
	}

	if cm.Data == nil || cm.Data[GroupMappingConfigMapKey] == "" {
		return mapping, nil
	}

	if err := yaml.Unmarshal([]byte(cm.Data[GroupMappingConfigMapKey]), mapping); err != nil {
		klog.Errorf("failed to parse ConfigMap %s: %s", g.name(), err.Error())
		return nil, bcode.ErrGroupMappingInvalidConfig
	}

	if mapping.Groups == nil {
		mapping.Groups = make(map[string][]model.GroupProjectRole)
	}

	return mapping, nil
}

// validateMappings checks that all referenced projects and roles exist.
func (g *groupMappingServiceImpl) validateMappings(ctx context.Context, groups map[string][]apisv1.GroupProjectRoleBase) error {
	for groupName, roles := range groups {
		for _, pr := range roles {
			// Validate project exists
			project := &model.Project{Name: pr.Project}
			if err := g.Store.Get(ctx, project); err != nil {
				if errors.Is(err, datastore.ErrRecordNotExist) {
					klog.Errorf("group %q references non-existent project %q", groupName, pr.Project)
					return bcode.ErrGroupMappingProjectNotExist
				}
				return err
			}

			// Validate role exists in the project
			role := &model.Role{
				Name:    pr.Role,
				Project: pr.Project,
			}
			if err := g.Store.Get(ctx, role); err != nil {
				if errors.Is(err, datastore.ErrRecordNotExist) {
					klog.Errorf("group %q references non-existent role %q in project %q", groupName, pr.Role, pr.Project)
					return bcode.ErrGroupMappingRoleNotExist
				}
				return err
			}
		}
	}
	return nil
}

// convertMappingToResponse converts the internal model to the API response DTO.
func convertMappingToResponse(mapping *model.GroupRoleMapping) *apisv1.GroupMappingResponse {
	resp := &apisv1.GroupMappingResponse{
		Groups: make(map[string][]apisv1.GroupProjectRoleBase),
	}
	for group, roles := range mapping.Groups {
		for _, r := range roles {
			resp.Groups[group] = append(resp.Groups[group], apisv1.GroupProjectRoleBase{
				Project: r.Project,
				Role:    r.Role,
			})
		}
	}
	return resp
}

// rolesEqual checks if two role slices contain the same roles (order-independent).
func rolesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool)
	for _, r := range a {
		set[r] = true
	}
	for _, r := range b {
		if !set[r] {
			return false
		}
	}
	return true
}
