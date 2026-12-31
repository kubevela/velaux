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
	"slices"
	"sort"
	"strings"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// PermissionSetService keeps permission sets and their grants.
type PermissionSetService interface {
	ListPermissionSets(ctx context.Context) ([]*apisv1.PermissionSet, error)
	GetPermissionSet(ctx context.Context, name string) (*apisv1.PermissionSet, error)
	CreatePermissionSet(ctx context.Context, req apisv1.PermissionSetRequest) (*apisv1.PermissionSet, error)
	UpdatePermissionSet(ctx context.Context, name string, req apisv1.PermissionSetRequest) (*apisv1.PermissionSet, error)
	DeletePermissionSet(ctx context.Context, name string) error
	// ListGrants is set's grants, or every set's with set empty, in project,
	// or in any project with project empty.
	ListGrants(ctx context.Context, set, project string) ([]*apisv1.PermissionSetGrant, error)
	Grant(ctx context.Context, set, project, creator string, subject apisv1.GrantSubject) (*apisv1.PermissionSetGrant, error)
	// Revoke removes set's grant id; with project given, only a grant in it.
	Revoke(ctx context.Context, set, id, project string) error
	Init(ctx context.Context) error
}

type permissionSetServiceImpl struct {
	Store datastore.DataStore `inject:"datastore"`
}

// NewPermissionSetService is the service keeping permission sets.
func NewPermissionSetService() PermissionSetService {
	return &permissionSetServiceImpl{}
}

// builtInPermissionSets ship with VelaUX and cannot be changed.
var builtInPermissionSets = []*model.PermissionSet{
	{
		Name: "health-reader", Alias: "Health Reader",
		Description: "Each application's health, and the projects it is in.",
		Rules: []model.PermissionRule{
			{Resources: []string{resourceProject}, Actions: []string{actionDetail, actionList}},
			{Resources: []string{"project:{projectName}/application:*"}, Actions: []string{actionList, actionHealth}},
		},
	},
	{
		Name: "catalog-reader", Alias: "Catalog Reader",
		Description: "Projects, applications and environments as entities, with their health; no specs or values.",
		Rules: []model.PermissionRule{
			{Resources: []string{resourceProject}, Actions: []string{actionDetail, actionList}},
			{Resources: []string{"project:{projectName}/application:*"}, Actions: []string{actionList, actionDetail, actionHealth}},
			{Resources: []string{"project:{projectName}/environment:*"}, Actions: []string{actionList, actionDetail}},
		},
	},
	{
		Name: "schema-reader", Alias: "Schema Reader",
		Description: "Definition and config template schemas, for forms and validation.",
		Rules: []model.PermissionRule{
			{Resources: []string{resourceDefinitions}, Actions: []string{actionList, actionSchema}},
			{Resources: []string{"configTemplate:*"}, Actions: []string{actionList, actionSchema}},
			{Resources: []string{resourceProjectDefinitions}, Actions: []string{actionList, actionSchema}},
			{Resources: []string{"project:{projectName}/configTemplate:*"}, Actions: []string{actionList, actionSchema}},
		},
	},
}

// keySets are the built-in sets that stand for what keys could name before
// sets: each allows what the routes it once let a key call check, and no more.
var keySets = []*model.PermissionSet{
	{
		Name: "applications-read", Alias: "Applications (read)",
		Description: "Read applications and everything under them; nothing that changes them.",
		Rules: []model.PermissionRule{
			{Resources: []string{"project:{projectName}/application:*"}, Actions: []string{actionList, actionDetail}},
			{Resources: []string{
				"project:{projectName}/application:*/component:*",
				"project:{projectName}/application:*/component:*/trait:*",
				"project:{projectName}/application:*/envBinding:*",
				"project:{projectName}/application:*/envBinding:*/record:*",
				"project:{projectName}/application:*/policy:*",
				"project:{projectName}/application:*/revision:*",
				"project:{projectName}/application:*/source:*",
				"project:{projectName}/application:*/trigger:*",
				"project:{projectName}/application:*/workflow:*",
				"project:{projectName}/application:*/workflow:*/record:*",
			}, Actions: []string{actionList, actionDetail}},
		},
	},
	{
		Name: "projects-read", Alias: "Projects (read)", Description: "Read projects, not their members, configs or secrets.",
		Rules: []model.PermissionRule{{Resources: []string{resourceProject}, Actions: []string{actionList, actionDetail}}},
	},
	{
		Name: "clusters-read", Alias: "Clusters (read)", Description: "Read clusters.",
		Rules: []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{actionList, actionDetail}}},
	},
	{
		Name: "definitions-read", Alias: "Definitions (read)", Description: "Read definitions and releases.",
		Rules: []model.PermissionRule{{Resources: []string{resourceDefinitions, "release:*"}, Actions: []string{actionList, actionDetail}}},
	},
	{
		Name: "addons-read", Alias: "Addons (read)", Description: "Read addons and which are enabled, not their status, which holds their args.",
		Rules: []model.PermissionRule{
			{Resources: []string{"addon:*"}, Actions: []string{actionList, actionDetail}},
			{Resources: []string{"addon:*"}, Actions: []string{actionStatus}, Effect: permissionDeny},
		},
	},
	{
		Name: "definitions-write", Alias: "Definitions (roll out)", Description: "Apply a global definition's spec, and stage and move releases.",
		Rules: []model.PermissionRule{
			{Resources: []string{resourceDefinitions}, Actions: []string{actionApply}},
			{Resources: []string{"release:*"}, Actions: []string{"create", "update"}},
		},
	},
	{
		Name: "hubs-read", Alias: "Hubs (read)", Description: "Read a Global Portal's hubs.",
		Rules: []model.PermissionRule{{Resources: []string{resourceHubs}, Actions: []string{actionList, actionDetail}}},
	},
	{
		Name: "hubs-write", Alias: "Hubs (add and edit)", Description: "Add and edit a Global Portal's hubs.",
		Rules: []model.PermissionRule{{Resources: []string{resourceHubs}, Actions: []string{"create", "update"}}},
	},
	{
		Name: "hubs-delete", Alias: "Hubs (remove)", Description: "Remove a Global Portal's hubs.",
		Rules: []model.PermissionRule{{Resources: []string{resourceHubs}, Actions: []string{"delete"}}},
	},
	{
		Name: "hubs-join", Alias: "Hubs (join tokens)", Description: "Mint the tokens hubs join a Global Portal with.",
		Rules: []model.PermissionRule{{Resources: []string{resourceHubs}, Actions: []string{"join"}}},
	},
}

// keySetNames maps each permission a key could name before sets to its set.
var keySetNames = map[string]string{
	model.KeyReadApplications: "applications-read",
	model.KeyReadProjects:     "projects-read",
	model.KeyReadClusters:     "clusters-read",
	model.KeyReadDefinitions:  "definitions-read",
	model.KeyReadAddons:       "addons-read",
	model.KeyWriteDefinitions: "definitions-write",
	model.KeyReadHubs:         "hubs-read",
	model.KeyWriteHubs:        "hubs-write",
	model.KeyDeleteHubs:       "hubs-delete",
	model.KeyJoinHubs:         "hubs-join",
}

// KeySetFor is the set a key's permission names: the set an old permission
// stands for, or the name itself.
func KeySetFor(name string) string {
	if set, ok := keySetNames[name]; ok {
		return set
	}
	return name
}

// hubManagementSets manage a Global Portal's hubs, so only a portal's keys
// may name them.
var hubManagementSets = map[string]bool{"hubs-read": true, "hubs-write": true, "hubs-delete": true, "hubs-join": true}

func init() {
	builtInPermissionSets = append(builtInPermissionSets, keySets...)
}

// builtInSet is the built-in set named name, or nil.
func builtInSet(name string) *model.PermissionSet {
	for _, s := range builtInPermissionSets {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// permissionSetExists is nil if name is a built-in set or one kept here.
func permissionSetExists(ctx context.Context, store datastore.DataStore, name string) error {
	if builtInSet(name) != nil {
		return nil
	}
	if err := store.Get(ctx, &model.PermissionSet{Name: name}); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrPermissionSetNotFound
		}
		return err
	}
	return nil
}

func (s *permissionSetServiceImpl) Init(ctx context.Context) error {
	for _, set := range builtInPermissionSets {
		want := *set
		want.BuiltIn = true
		have := &model.PermissionSet{Name: set.Name}
		err := s.Store.Get(ctx, have)
		switch {
		case errors.Is(err, datastore.ErrRecordNotExist):
			if err := s.Store.Add(ctx, &want); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			have.Alias, have.Description, have.Rules, have.BuiltIn = want.Alias, want.Description, want.Rules, true
			if err := s.Store.Put(ctx, have); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *permissionSetServiceImpl) ListPermissionSets(ctx context.Context) ([]*apisv1.PermissionSet, error) {
	entities, err := s.Store.List(ctx, &model.PermissionSet{}, nil)
	if err != nil {
		return nil, err
	}
	grants, err := s.grants(ctx, "")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, g := range grants {
		counts[g.Set]++
	}
	out := make([]*apisv1.PermissionSet, 0, len(entities))
	for _, e := range entities {
		set := e.(*model.PermissionSet)
		out = append(out, convertPermissionSet(set, counts[set.Name]))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *permissionSetServiceImpl) GetPermissionSet(ctx context.Context, name string) (*apisv1.PermissionSet, error) {
	set, err := s.set(ctx, name)
	if err != nil {
		return nil, err
	}
	grants, err := s.grants(ctx, name)
	if err != nil {
		return nil, err
	}
	return convertPermissionSet(set, len(grants)), nil
}

func (s *permissionSetServiceImpl) CreatePermissionSet(ctx context.Context, req apisv1.PermissionSetRequest) (*apisv1.PermissionSet, error) {
	if err := validPermissionSet(req); err != nil {
		return nil, err
	}
	set := &model.PermissionSet{Name: req.Name, Alias: req.Alias, Description: req.Description, Rules: modelRules(req.Rules)}
	if err := s.Store.Add(ctx, set); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrPermissionSetExists
		}
		return nil, err
	}
	return convertPermissionSet(set, 0), nil
}

func (s *permissionSetServiceImpl) UpdatePermissionSet(ctx context.Context, name string, req apisv1.PermissionSetRequest) (*apisv1.PermissionSet, error) {
	req.Name = name
	if err := validPermissionSet(req); err != nil {
		return nil, err
	}
	set, err := s.set(ctx, name)
	if err != nil {
		return nil, err
	}
	if set.BuiltIn {
		return nil, bcode.ErrPermissionSetBuiltIn
	}
	set.Alias, set.Description, set.Rules = req.Alias, req.Description, modelRules(req.Rules)
	if err := s.Store.Put(ctx, set); err != nil {
		return nil, err
	}
	return s.GetPermissionSet(ctx, name)
}

func (s *permissionSetServiceImpl) DeletePermissionSet(ctx context.Context, name string) error {
	set, err := s.set(ctx, name)
	if err != nil {
		return err
	}
	if set.BuiltIn {
		return bcode.ErrPermissionSetBuiltIn
	}
	grants, err := s.grants(ctx, name)
	if err != nil {
		return err
	}
	if len(grants) > 0 {
		return bcode.ErrPermissionSetGranted
	}
	return s.Store.Delete(ctx, set)
}

func (s *permissionSetServiceImpl) ListGrants(ctx context.Context, set, project string) ([]*apisv1.PermissionSetGrant, error) {
	if set != "" {
		if _, err := s.set(ctx, set); err != nil {
			return nil, err
		}
	}
	grants, err := s.grants(ctx, set)
	if err != nil {
		return nil, err
	}
	out := []*apisv1.PermissionSetGrant{}
	for _, g := range grants {
		if project == "" || g.Project == project {
			out = append(out, convertGrant(g))
		}
	}
	return out, nil
}

func (s *permissionSetServiceImpl) Grant(ctx context.Context, set, project, creator string, subject apisv1.GrantSubject) (*apisv1.PermissionSetGrant, error) {
	if project == "" || subject.Name == "" ||
		!slices.Contains([]string{model.GrantToUser, model.GrantToGroup, model.GrantToServiceAccount}, subject.Kind) {
		return nil, bcode.ErrInvalidGrant
	}
	if _, err := s.set(ctx, set); err != nil {
		return nil, err
	}
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	g := &model.PermissionSetGrant{ID: id, Set: set, SubjectKind: subject.Kind, SubjectName: subject.Name, Project: project, Creator: creator}
	if err := s.Store.Add(ctx, g); err != nil {
		return nil, err
	}
	return convertGrant(g), nil
}

func (s *permissionSetServiceImpl) Revoke(ctx context.Context, set, id, project string) error {
	g := &model.PermissionSetGrant{ID: id}
	if err := s.Store.Get(ctx, g); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrGrantNotFound
		}
		return err
	}
	if g.Set != set || (project != "" && g.Project != project) {
		return bcode.ErrGrantNotFound
	}
	return s.Store.Delete(ctx, g)
}

func (s *permissionSetServiceImpl) set(ctx context.Context, name string) (*model.PermissionSet, error) {
	set := &model.PermissionSet{Name: name}
	if err := s.Store.Get(ctx, set); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrPermissionSetNotFound
		}
		return nil, err
	}
	return set, nil
}

func (s *permissionSetServiceImpl) grants(ctx context.Context, set string) ([]*model.PermissionSetGrant, error) {
	return listGrants(ctx, s.Store, set)
}

func listGrants(ctx context.Context, store datastore.DataStore, set string) ([]*model.PermissionSetGrant, error) {
	entities, err := store.List(ctx, &model.PermissionSetGrant{Set: set}, nil)
	if err != nil {
		return nil, err
	}
	out := make([]*model.PermissionSetGrant, 0, len(entities))
	for _, e := range entities {
		out = append(out, e.(*model.PermissionSetGrant))
	}
	return out, nil
}

// grantedPermissions is the permissions user holds through permission set
// grants: grants in projectName, and, with withPlatform, grants in every
// project. A grant in one project carries only the set's rules on that
// project; a grant in every project carries them all.
func grantedPermissions(ctx context.Context, store datastore.DataStore, user *model.User, projectName string, withPlatform bool) ([]*model.Permission, error) {
	grants, err := listGrants(ctx, store, "")
	if err != nil {
		return nil, err
	}
	held, err := grantGroupsOf(ctx, store, user)
	if err != nil {
		return nil, err
	}
	sets := map[string]*model.PermissionSet{}
	var out []*model.Permission
	for _, g := range grants {
		if !grantedTo(g, user, held) {
			continue
		}
		everywhere := g.Project == model.AllProjects
		inProject := !everywhere && projectName != "" && g.Project == projectName
		if !inProject && (!everywhere || !withPlatform) {
			continue
		}
		set, ok := sets[g.Set]
		if !ok {
			set = &model.PermissionSet{Name: g.Set}
			if err := store.Get(ctx, set); err != nil {
				if errors.Is(err, datastore.ErrRecordNotExist) {
					sets[g.Set] = nil
					continue
				}
				return nil, err
			}
			sets[g.Set] = set
		}
		if set == nil {
			continue
		}
		out = append(out, setPermissions(set, g.Project)...)
	}
	return out, nil
}

// setPermissions is set's rules as permissions in project, or in every
// project with AllProjects. In one project, only the rules on it apply.
func setPermissions(set *model.PermissionSet, project string) []*model.Permission {
	var out []*model.Permission
	for _, rule := range set.Rules {
		if project != model.AllProjects && !onProject(rule) {
			continue
		}
		resources := make([]string, 0, len(rule.Resources))
		for _, r := range rule.Resources {
			resources = append(resources, strings.ReplaceAll(r, "{projectName}", project))
		}
		out = append(out, &model.Permission{Name: "set:" + set.Name, Resources: resources, Actions: rule.Actions, Effect: rule.Effect})
	}
	return out
}

// grantedTo is whether g names user: by name, as a service account only if
// the user is one, or through a group held counts for it.
func grantedTo(g *model.PermissionSetGrant, user *model.User, held grantGroups) bool {
	switch g.SubjectKind {
	case model.GrantToUser:
		return !user.Service && g.SubjectName == user.Name
	case model.GrantToServiceAccount:
		return user.Service && g.SubjectName == user.Name
	case model.GrantToGroup:
		if g.Project == model.AllProjects {
			return slices.Contains(held.everywhere, g.SubjectName)
		}
		return slices.Contains(held.inProject, g.SubjectName)
	}
	return false
}

// grantGroups are the groups a person's group grants may match: in one project,
// and in every project, which applies on the platform too.
type grantGroups struct {
	inProject, everywhere []string
}

// grantGroupsOf is the groups user's grants may match. A group user holds on
// the Global Portal's word alone counts only as far as this hub takes that
// word: in a project where it takes every project role from the portal, and
// in every project where it takes every platform role as well. A group from
// sign-in or from this hub's own SCIM directory always counts.
func grantGroupsOf(ctx context.Context, store datastore.DataStore, user *model.User) (grantGroups, error) {
	held := grantGroups{inProject: user.Groups, everywhere: user.Groups}
	portalOnly := func(g string) bool {
		return slices.Contains(user.ScimGroups, g) && !slices.Contains(user.SignInGroups, g)
	}
	if !slices.ContainsFunc(user.Groups, portalOnly) {
		return held, nil
	}
	t := model.NewPortalTrust()
	if err := store.Get(ctx, t); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return held, nil
		}
		return held, err
	}
	if t.PortalKey == "" {
		return held, nil
	}
	entities, err := store.List(ctx, &model.ScimGroup{}, nil)
	if err != nil {
		return held, err
	}
	directory := make([]*model.ScimGroup, 0, len(entities))
	for _, e := range entities {
		directory = append(directory, e.(*model.ScimGroup))
	}
	own := scimGroupsOf(directory, user.Name)
	keep := func(project, platform bool) []string {
		if project && platform {
			return user.Groups
		}
		return slices.DeleteFunc(slices.Clone(user.Groups), func(g string) bool { return portalOnly(g) && !slices.Contains(own, g) })
	}
	projectWhole := t.PortalProjectRoles == model.PortalRolesAll
	held.inProject = keep(projectWhole, true)
	held.everywhere = keep(projectWhole, t.PortalRoles == model.PortalRolesAll)
	return held, nil
}

// onProject is whether every resource of rule is on the project a set is
// granted in.
func onProject(rule model.PermissionRule) bool {
	for _, r := range rule.Resources {
		if r != resourceProject && !strings.HasPrefix(r, "project:{projectName}/") {
			return false
		}
	}
	return len(rule.Resources) > 0
}

func validPermissionSet(req apisv1.PermissionSetRequest) error {
	if req.Name == "" || len(req.Rules) == 0 {
		return bcode.ErrInvalidPermissionSet
	}
	for _, r := range req.Rules {
		if !validRule(r) {
			return bcode.ErrInvalidPermissionSet
		}
	}
	return nil
}

// validRule is whether r names resources and actions, and Allow, Deny or no effect.
func validRule(r apisv1.PermissionRule) bool {
	return len(r.Resources) > 0 && len(r.Actions) > 0 && (r.Effect == "" || r.Effect == permissionAllow || r.Effect == permissionDeny)
}

// dtoRules is rules as the API writes them; none is nil.
func dtoRules(rules []model.PermissionRule) []apisv1.PermissionRule {
	var out []apisv1.PermissionRule
	for _, r := range rules {
		out = append(out, apisv1.PermissionRule{Resources: r.Resources, Actions: r.Actions, Effect: r.Effect})
	}
	return out
}

func modelRules(rules []apisv1.PermissionRule) []model.PermissionRule {
	out := make([]model.PermissionRule, 0, len(rules))
	for _, r := range rules {
		out = append(out, model.PermissionRule{Resources: r.Resources, Actions: r.Actions, Effect: r.Effect})
	}
	return out
}

func convertPermissionSet(set *model.PermissionSet, grants int) *apisv1.PermissionSet {
	rules := make([]apisv1.PermissionRule, 0, len(set.Rules))
	for _, r := range set.Rules {
		rules = append(rules, apisv1.PermissionRule{Resources: r.Resources, Actions: r.Actions, Effect: r.Effect})
	}
	return &apisv1.PermissionSet{Name: set.Name, Alias: set.Alias, Description: set.Description, BuiltIn: set.BuiltIn,
		Rules: rules, Grants: grants, CreateTime: set.CreateTime, UpdateTime: set.UpdateTime}
}

func convertGrant(g *model.PermissionSetGrant) *apisv1.PermissionSetGrant {
	return &apisv1.PermissionSetGrant{ID: g.ID, Set: g.Set, Subject: apisv1.GrantSubject{Kind: g.SubjectKind, Name: g.SubjectName},
		Project: g.Project, Creator: g.Creator, CreateTime: g.CreateTime}
}
