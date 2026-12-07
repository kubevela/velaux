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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func scimGroupNotFound(id string) *ScimError {
	return &ScimError{Status: http.StatusNotFound, Detail: fmt.Sprintf("group %q not found", id)}
}

func (s *scimServiceImpl) allGroups(ctx context.Context) ([]*model.ScimGroup, error) {
	entities, err := s.Store.List(ctx, &model.ScimGroup{}, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	out := make([]*model.ScimGroup, 0, len(entities))
	for _, e := range entities {
		out = append(out, e.(*model.ScimGroup))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	return out, nil
}

func (s *scimServiceImpl) group(ctx context.Context, id string) (*model.ScimGroup, error) {
	g := &model.ScimGroup{ID: id}
	if err := s.Store.Get(ctx, g); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, scimGroupNotFound(id)
		}
		return nil, err
	}
	return g, nil
}

func (s *scimServiceImpl) toScimGroup(ctx context.Context, g *model.ScimGroup, withMembers bool) apisv1.ScimGroup {
	out := apisv1.ScimGroup{
		Schemas:     []string{apisv1.ScimGroupSchema},
		ID:          g.ID,
		ExternalID:  g.ExternalID,
		DisplayName: g.DisplayName,
		Meta:        &apisv1.ScimMeta{ResourceType: "Group", Created: g.CreateTime, LastModified: g.UpdateTime, Location: "/scim/v2/Groups/" + g.ID},
	}
	if !withMembers {
		return out
	}
	for _, name := range g.Members {
		if u, err := s.person(ctx, name); err == nil {
			out.Members = append(out.Members, apisv1.ScimMember{Value: name, Display: scimUserName(u), Ref: "/scim/v2/Users/" + name})
		}
	}
	return out
}

func (s *scimServiceImpl) ListGroups(ctx context.Context, filter string, startIndex, count int, withMembers bool) (*apisv1.ScimListResponse, error) {
	attr, value, err := parseScimFilter(filter)
	if err != nil {
		return nil, err
	}
	var match func(*model.ScimGroup) bool
	switch attr {
	case "":
		match = func(*model.ScimGroup) bool { return true }
	case "displayname":
		match = func(g *model.ScimGroup) bool { return strings.EqualFold(g.DisplayName, value) }
	case "externalid":
		match = func(g *model.ScimGroup) bool { return g.ExternalID == value }
	case "id":
		match = func(g *model.ScimGroup) bool { return g.ID == value }
	default:
		return nil, unfilterable("groups", attr)
	}
	groups, err := s.allGroups(ctx)
	if err != nil {
		return nil, err
	}
	var found []*model.ScimGroup
	for _, g := range groups {
		if match(g) {
			found = append(found, g)
		}
	}
	return scimPage(len(found), startIndex, count, func(i int) interface{} { return s.toScimGroup(ctx, found[i], withMembers) }), nil
}

func (s *scimServiceImpl) GetGroup(ctx context.Context, id string, withMembers bool) (*apisv1.ScimGroup, error) {
	g, err := s.group(ctx, id)
	if err != nil {
		return nil, err
	}
	out := s.toScimGroup(ctx, g, withMembers)
	return &out, nil
}

func (s *scimServiceImpl) CreateGroup(ctx context.Context, in apisv1.ScimGroup) (*apisv1.ScimGroup, error) {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return nil, turnErr
	}
	defer release()
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	g := &model.ScimGroup{ID: id}
	if err := s.write(ctx, g, nil, in.DisplayName, in.ExternalID, memberNames(in.Members), true); err != nil {
		return nil, err
	}
	klog.Infof("SCIM made group %s (%s) with %d members", g.DisplayName, g.ID, len(g.Members))
	out := s.toScimGroup(ctx, g, true)
	return &out, nil
}

func (s *scimServiceImpl) ReplaceGroup(ctx context.Context, id string, in apisv1.ScimGroup) (*apisv1.ScimGroup, error) {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return nil, turnErr
	}
	defer release()
	g, err := s.group(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.write(ctx, g, g.Members, in.DisplayName, in.ExternalID, memberNames(in.Members), false); err != nil {
		return nil, err
	}
	out := s.toScimGroup(ctx, g, true)
	return &out, nil
}

func (s *scimServiceImpl) PatchGroup(ctx context.Context, id string, patch apisv1.ScimPatch) (*apisv1.ScimGroup, error) {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return nil, turnErr
	}
	defer release()
	g, err := s.group(ctx, id)
	if err != nil {
		return nil, err
	}
	name, externalID, members := g.DisplayName, g.ExternalID, append([]string(nil), g.Members...)
	for _, op := range patch.Operations {
		if err := applyScimGroupOp(&name, &externalID, &members, op); err != nil {
			return nil, err
		}
	}
	if err := s.write(ctx, g, g.Members, name, externalID, members, false); err != nil {
		return nil, err
	}
	out := s.toScimGroup(ctx, g, true)
	return &out, nil
}

func (s *scimServiceImpl) DeleteGroup(ctx context.Context, id string) error {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return turnErr
	}
	defer release()
	g, err := s.group(ctx, id)
	if err != nil {
		return err
	}
	groups, err := s.allGroups(ctx)
	if err != nil {
		return err
	}
	if err := s.keepAnAdmin(ctx, without(groups, g.ID)); err != nil {
		return err
	}
	if err := s.Store.Delete(ctx, g); err != nil {
		return err
	}
	klog.Infof("SCIM deleted group %s (%s)", g.DisplayName, g.ID)
	return s.syncMembers(ctx, g.Members)
}

func memberNames(members []apisv1.ScimMember) []string {
	names := make([]string, 0, len(members))
	for _, m := range members {
		names = append(names, m.Value)
	}
	return names
}

// write saves g as named, with members, and brings the groups of everyone it
// had (was) or has now up to date.
func (s *scimServiceImpl) write(ctx context.Context, g *model.ScimGroup, was []string, name, externalID string, members []string, isNew bool) error {
	if strings.TrimSpace(name) == "" {
		return &ScimError{Status: http.StatusBadRequest, ScimType: "invalidValue", Detail: "a group needs a displayName"}
	}
	groups, err := s.allGroups(ctx)
	if err != nil {
		return err
	}
	for _, other := range groups {
		if other.ID != g.ID && other.DisplayName == name {
			return &ScimError{Status: http.StatusConflict, ScimType: "uniqueness", Detail: fmt.Sprintf("a group is named %q already", name)}
		}
	}
	// A member gone since they joined, deleted outside SCIM, is dropped; a
	// new one must be a user here.
	var kept []string
	for _, m := range uniqueSorted(members) {
		if strings.TrimSpace(m) == "" {
			return &ScimError{Status: http.StatusBadRequest, ScimType: "invalidValue", Detail: "each member needs a value, the user's id"}
		}
		if _, err := s.person(ctx, m); err != nil {
			var e *ScimError
			switch {
			case !errors.As(err, &e) || e.Status != http.StatusNotFound:
				return err
			case !slices.Contains(was, m):
				return &ScimError{Status: http.StatusBadRequest, ScimType: "invalidValue", Detail: fmt.Sprintf("member %q is not a user here", m)}
			}
			continue
		}
		kept = append(kept, m)
	}
	members = kept
	next := *g
	next.DisplayName, next.ExternalID, next.Members = name, externalID, members
	if err := s.keepAnAdmin(ctx, append(without(groups, g.ID), &next)); err != nil {
		return err
	}
	g.DisplayName, g.ExternalID, g.Members = name, externalID, members
	if isNew {
		err = s.Store.Add(ctx, g)
	} else {
		err = s.Store.Put(ctx, g)
	}
	if err != nil {
		return err
	}
	return s.syncMembers(ctx, append(append([]string(nil), was...), members...))
}

func uniqueSorted(names []string) []string {
	out := append([]string(nil), names...)
	sort.Strings(out)
	return slices.Compact(out)
}

// leaveGroups takes the user out of every group that has them.
func (s *scimServiceImpl) leaveGroups(ctx context.Context, user string) error {
	groups, err := s.allGroups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if i := slices.Index(g.Members, user); i >= 0 {
			g.Members = slices.Delete(g.Members, i, i+1)
			if err := s.Store.Put(ctx, g); err != nil {
				return err
			}
		}
	}
	return s.syncMembers(ctx, []string{user})
}

// scimGroupsOf is the names of the groups that have user as a member.
func scimGroupsOf(groups []*model.ScimGroup, user string) []string {
	var held []string
	for _, g := range groups {
		if slices.Contains(g.Members, user) {
			held = append(held, g.DisplayName)
		}
	}
	return held
}

// keepAnAdmin refuses a change that, with the groups as after would have
// them, leaves no admin able to sign in where one could before.
func (s *scimServiceImpl) keepAnAdmin(ctx context.Context, after []*model.ScimGroup) error {
	if s.GroupMappingService == nil {
		return nil
	}
	info, err := s.SystemInfoService.Get(ctx)
	if err != nil {
		return err
	}
	admins, err := signInAdmins(ctx, s.Store, info.SSOOnly)
	if err != nil || len(admins) == 0 {
		return err
	}
	for name := range admins {
		u := &model.User{Name: name}
		if err := s.Store.Get(ctx, u); err != nil {
			return err
		}
		u.SetScimGroups(scimGroupsOf(after, name))
		granted, mapped, err := s.GroupMappingService.PlatformRolesFor(ctx, u.Groups)
		if err != nil {
			return err
		}
		if mapped {
			u.UserRoles, _ = groupPlatformRoles(u, granted)
		}
		if canSignInAsAdmin(u, info.SSOOnly) {
			return nil
		}
	}
	return &ScimError{Status: http.StatusBadRequest, ScimType: "mutability", Detail: "this would leave no admin who can sign in; make another admin first"}
}

// without is groups with the one whose ID is id left out.
func without(groups []*model.ScimGroup, id string) []*model.ScimGroup {
	out := make([]*model.ScimGroup, 0, len(groups))
	for _, g := range groups {
		if g.ID != id {
			out = append(out, g)
		}
	}
	return out
}

// syncMembers gives each user the groups that have them now, and the platform
// and project roles those groups map to.
func (s *scimServiceImpl) syncMembers(ctx context.Context, users []string) error {
	groups, err := s.allGroups(ctx)
	if err != nil {
		return err
	}
	for _, name := range uniqueSorted(users) {
		u := &model.User{Name: name}
		if err := s.Store.Get(ctx, u); err != nil {
			if errors.Is(err, datastore.ErrRecordNotExist) {
				continue
			}
			return err
		}
		u.SetScimGroups(scimGroupsOf(groups, name))
		if s.GroupMappingService != nil {
			roles, mapped, err := s.GroupMappingService.PlatformRolesFor(ctx, u.Groups)
			if err != nil {
				return err
			}
			if mapped {
				syncGroupPlatformRoles(u, roles)
			}
		}
		if err := s.Store.Put(ctx, u); err != nil {
			return err
		}
		if s.GroupMappingService != nil {
			if err := s.GroupMappingService.SyncUserGroupMappings(ctx, u.Name, u.Groups); err != nil {
				klog.Errorf("failed to sync group mappings for user %s: %s", u.Name, err.Error())
			}
		}
	}
	return nil
}

// memberPath is a path naming one member, as Okta removes them: members[value eq "id"].
var memberPath = regexp.MustCompile(`^(?i:members)\[\s*(?i:value)\s+(?i:eq)\s+"([^"]*)"\s*\]$`)

// applyScimGroupOp applies one PATCH operation to a group's name, external id and members.
func applyScimGroupOp(name, externalID *string, members *[]string, op apisv1.ScimPatchOp) error {
	invalid := func(detail string) error {
		return &ScimError{Status: http.StatusBadRequest, ScimType: "invalidValue", Detail: detail}
	}
	kind := strings.ToLower(op.Op)
	if kind != "add" && kind != "replace" && kind != "remove" {
		return invalid(fmt.Sprintf("%q is not a PATCH operation", op.Op))
	}
	if op.Path == "" {
		if kind == "remove" {
			return &ScimError{Status: http.StatusBadRequest, ScimType: "noTarget", Detail: "a remove names a path"}
		}
		var attrs map[string]json.RawMessage
		if err := json.Unmarshal(op.Value, &attrs); err != nil {
			return invalid("a PATCH without a path carries an object of attributes")
		}
		for path, value := range attrs {
			if strings.EqualFold(path, "id") || strings.EqualFold(path, "schemas") || strings.EqualFold(path, "meta") {
				continue
			}
			if err := applyScimGroupOp(name, externalID, members, apisv1.ScimPatchOp{Op: kind, Path: path, Value: value}); err != nil {
				return err
			}
		}
		return nil
	}
	if m := memberPath.FindStringSubmatch(op.Path); m != nil {
		if kind != "remove" {
			return invalid("a member is added to members, not to members[...]")
		}
		*members = slices.DeleteFunc(*members, func(n string) bool { return n == m[1] })
		return nil
	}
	if kind == "remove" && strings.EqualFold(op.Path, "displayName") {
		return &ScimError{Status: http.StatusBadRequest, ScimType: "mutability", Detail: "displayName is required"}
	}
	switch strings.ToLower(op.Path) {
	case "displayname", "externalid":
		var v string
		if kind != "remove" {
			if err := json.Unmarshal(op.Value, &v); err != nil {
				return invalid(fmt.Sprintf("%s takes a string", op.Path))
			}
		}
		if strings.EqualFold(op.Path, "displayname") {
			*name = v
		} else {
			*externalID = v
		}
	case "members":
		var given []apisv1.ScimMember
		if len(op.Value) > 0 && string(op.Value) != "null" {
			if err := json.Unmarshal(op.Value, &given); err != nil {
				return invalid("members takes a list of members")
			}
		}
		names := memberNames(given)
		switch {
		case kind == "add":
			*members = append(*members, names...)
		case kind == "replace":
			*members = names
		case len(names) == 0:
			*members = nil
		default:
			*members = slices.DeleteFunc(*members, func(n string) bool { return slices.Contains(names, n) })
		}
	}
	return nil
}
