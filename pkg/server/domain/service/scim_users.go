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
	"sort"
	"strconv"
	"strings"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// ScimMaxResults is the most resources one SCIM list returns.
const ScimMaxResults = 200

// ScimError is a refusal in SCIM's terms: an HTTP status and, where SCIM
// names one, the kind of problem (RFC 7644 3.12).
type ScimError struct {
	Status   int
	ScimType string
	Detail   string
}

func (e *ScimError) Error() string { return e.Detail }

// The kinds of problem a ScimError names.
const (
	scimInvalidValue = "invalidValue"
	scimNoTarget     = "noTarget"
	scimMutability   = "mutability"
)

// The operations of a SCIM PATCH, lower-cased.
const (
	scimOpAdd     = "add"
	scimOpReplace = "replace"
	scimOpRemove  = "remove"
)

// scimInvalid is a refusal of a value SCIM cannot take.
func scimInvalid(detail string) error {
	return &ScimError{Status: http.StatusBadRequest, ScimType: scimInvalidValue, Detail: detail}
}

func scimNotFound(id string) *ScimError {
	return &ScimError{Status: http.StatusNotFound, Detail: fmt.Sprintf("user %q not found", id)}
}

// ScimService is the SCIM 2.0 service provider an identity provider pushes people to.
type ScimService interface {
	ListUsers(ctx context.Context, filter string, startIndex, count int) (*apisv1.ScimListResponse, error)
	GetUser(ctx context.Context, id string) (*apisv1.ScimUser, error)
	CreateUser(ctx context.Context, in apisv1.ScimUser) (*apisv1.ScimUser, error)
	ReplaceUser(ctx context.Context, id string, in apisv1.ScimUser) (*apisv1.ScimUser, error)
	PatchUser(ctx context.Context, id string, patch apisv1.ScimPatch) (*apisv1.ScimUser, error)
	// DeleteUser disables the user and keeps them, out of the provider's sight;
	// their personal details are kept, cleared or masked as the settings say.
	DeleteUser(ctx context.Context, id string) error

	// Settings are what SCIM keeps of a person.
	Settings(ctx context.Context) (model.ScimSettings, error)
	// GetSettings are the settings and how many users hold each personal detail.
	GetSettings(ctx context.Context) (*apisv1.ScimSettingsResponse, error)
	// UpdateSettings saves the settings and erases what they no longer keep.
	UpdateSettings(ctx context.Context, in apisv1.ScimSettings) (*apisv1.ScimSettingsResponse, error)

	// ListGroups and GetGroup leave the members out unless withMembers.
	ListGroups(ctx context.Context, filter string, startIndex, count int, withMembers bool) (*apisv1.ScimListResponse, error)
	GetGroup(ctx context.Context, id string, withMembers bool) (*apisv1.ScimGroup, error)
	CreateGroup(ctx context.Context, in apisv1.ScimGroup) (*apisv1.ScimGroup, error)
	ReplaceGroup(ctx context.Context, id string, in apisv1.ScimGroup) (*apisv1.ScimGroup, error)
	PatchGroup(ctx context.Context, id string, patch apisv1.ScimPatch) (*apisv1.ScimGroup, error)
	DeleteGroup(ctx context.Context, id string) error
}

type scimServiceImpl struct {
	Store               datastore.DataStore `inject:"datastore"`
	UserService         UserService         `inject:""`
	SystemInfoService   SystemInfoService   `inject:""`
	ProjectService      ProjectService      `inject:""`
	GroupMappingService GroupMappingService `inject:""`
	// lease is how long SCIM's turn lasts and is waited for; zero is defaultLease.
	lease leaseTimes
}

// NewScimService is the SCIM service provider.
func NewScimService() ScimService {
	return &scimServiceImpl{}
}

// people is every user but service accounts and those the provider deleted, by name.
// scimHolds is whether SCIM may see and change a user: one it made, or took
// over by a create naming their email, and has not deleted. A local user is
// never reached by their name.
func scimHolds(u *model.User) bool {
	return u.Provisioned && !u.Service && !u.ScimDeleted
}

func (s *scimServiceImpl) people(ctx context.Context) ([]*model.User, error) {
	entities, err := s.Store.List(ctx, &model.User{}, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	var out []*model.User
	for _, e := range entities {
		if u := e.(*model.User); scimHolds(u) {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *scimServiceImpl) ListUsers(ctx context.Context, filter string, startIndex, count int) (*apisv1.ScimListResponse, error) {
	match, err := scimUserFilter(filter)
	if err != nil {
		return nil, err
	}
	people, err := s.people(ctx)
	if err != nil {
		return nil, err
	}
	var found []*model.User
	for _, u := range people {
		if match(u) {
			found = append(found, u)
		}
	}
	return scimPage(len(found), startIndex, count, func(i int) interface{} { return toScimUser(found[i]) }), nil
}

// scimPage is the page of total resources from startIndex, counted from 1, of at most count.
func scimPage(total, startIndex, count int, resource func(i int) interface{}) *apisv1.ScimListResponse {
	if startIndex < 1 {
		startIndex = 1
	}
	if count <= 0 || count > ScimMaxResults {
		count = ScimMaxResults
	}
	resp := &apisv1.ScimListResponse{Schemas: []string{apisv1.ScimListResponseSchema}, TotalResults: total, StartIndex: startIndex, Resources: []interface{}{}}
	for i := startIndex - 1; i < total && len(resp.Resources) < count; i++ {
		resp.Resources = append(resp.Resources, resource(i))
	}
	resp.ItemsPerPage = len(resp.Resources)
	return resp
}

// scimFilterExpr is the one filter form providers send to find a user: attribute eq "value".
var scimFilterExpr = regexp.MustCompile(`^\s*([A-Za-z.]+)\s+(?i:eq)\s+"((?:[^"\\]|\\.)*)"\s*$`)

// parseScimFilter is the attribute, lower-cased, and value of a filter of the
// one form providers send to find a resource; an empty filter is "".
func parseScimFilter(filter string) (attr, value string, err error) {
	if strings.TrimSpace(filter) == "" {
		return "", "", nil
	}
	m := scimFilterExpr.FindStringSubmatch(filter)
	if m == nil {
		return "", "", &ScimError{Status: http.StatusBadRequest, ScimType: "invalidFilter", Detail: `only one attribute eq "value" filter is supported`}
	}
	value, uerr := strconv.Unquote(`"` + m[2] + `"`)
	if uerr != nil {
		value = m[2]
	}
	return strings.ToLower(m[1]), value, nil
}

func unfilterable(kind, attr string) error {
	return &ScimError{Status: http.StatusBadRequest, ScimType: "invalidFilter", Detail: fmt.Sprintf("%s cannot be filtered by %s", kind, attr)}
}

func scimUserFilter(filter string) (func(*model.User) bool, error) {
	attr, value, err := parseScimFilter(filter)
	if err != nil {
		return nil, err
	}
	switch attr {
	case "":
		return func(*model.User) bool { return true }, nil
	case "username":
		return func(u *model.User) bool { return strings.EqualFold(scimUserName(u), value) }, nil
	case "externalid":
		return func(u *model.User) bool { return u.ExternalID == value }, nil
	case "id":
		return func(u *model.User) bool { return u.Name == value }, nil
	case "emails.value", "emails":
		return func(u *model.User) bool { return strings.EqualFold(u.Email, value) }, nil
	}
	return nil, unfilterable("users", attr)
}

// scimUserName is the provider's userName for a user, or their email where it never sent one.
func scimUserName(u *model.User) string {
	if u.ScimUserName != "" {
		return u.ScimUserName
	}
	return u.Email
}

func toScimUser(u *model.User) apisv1.ScimUser {
	active := apisv1.ScimBool(!u.Disabled)
	out := apisv1.ScimUser{
		Schemas:    []string{apisv1.ScimUserSchema},
		ID:         u.Name,
		ExternalID: u.ExternalID,
		UserName:   scimUserName(u),
		Active:     &active,
		Title:      u.Title,
		Meta:       &apisv1.ScimMeta{ResourceType: "User", Created: u.CreateTime, LastModified: u.UpdateTime, Location: "/scim/v2/Users/" + u.Name},
	}
	if !u.AliasFromName {
		out.DisplayName = u.Alias
	}
	if u.GivenName != "" || u.FamilyName != "" || u.FormattedName != "" {
		out.Name = &apisv1.ScimName{Formatted: u.FormattedName, GivenName: u.GivenName, FamilyName: u.FamilyName}
	}
	if u.Department != "" {
		out.Schemas = append(out.Schemas, apisv1.ScimEnterpriseUserSchema)
		out.Enterprise = &apisv1.ScimEnterpriseUser{Department: u.Department}
	}
	if u.Email != "" {
		kind := u.EmailType
		if kind == "" {
			kind = "work"
		}
		out.Emails = []apisv1.ScimEmail{{Value: u.Email, Type: kind, Primary: true}}
	}
	return out
}

func (s *scimServiceImpl) person(ctx context.Context, id string) (*model.User, error) {
	u := &model.User{Name: id}
	if err := s.Store.Get(ctx, u); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, scimNotFound(id)
		}
		return nil, err
	}
	if !scimHolds(u) {
		return nil, scimNotFound(id)
	}
	return u, nil
}

func (s *scimServiceImpl) GetUser(ctx context.Context, id string) (*apisv1.ScimUser, error) {
	u, err := s.person(ctx, id)
	if err != nil {
		return nil, err
	}
	out := toScimUser(u)
	return &out, nil
}

// emailOf is the address sign-in matches the user by: the primary email, the
// first, or a userName that is one.
func emailOf(in apisv1.ScimUser) string {
	for _, e := range in.Emails {
		if e.Primary && e.Value != "" {
			return e.Value
		}
	}
	if len(in.Emails) > 0 && in.Emails[0].Value != "" {
		return in.Emails[0].Value
	}
	if strings.Contains(in.UserName, "@") {
		return in.UserName
	}
	return ""
}

// scimLease is the turn SCIM's writes take, across every replica sharing
// the store: each reads users and groups, changes them and writes them
// back, and a provider sends several at once.
const scimLease = "scim-writes"

// turn waits for SCIM's turn, and answers the context to write under and its
// release. A turn still held by another when the wait runs out is
// ErrScimBusy, which SCIM's routes answer as 503 for the provider to retry.
func (s *scimServiceImpl) turn(ctx context.Context) (context.Context, func(), error) {
	times := s.lease
	if times == (leaseTimes{}) {
		times = defaultLease
	}
	held, release, err := holdLease(ctx, s.Store, scimLease, times)
	if errors.Is(err, errLeaseBusy) {
		return nil, nil, bcode.ErrScimBusy
	}
	return held, release, err
}

// aliasOf is the name VelaUX shows for the user.
func aliasOf(in apisv1.ScimUser) string {
	if in.DisplayName != "" {
		return in.DisplayName
	}
	if in.Name == nil {
		return ""
	}
	if in.Name.Formatted != "" {
		return in.Name.Formatted
	}
	return strings.TrimSpace(in.Name.GivenName + " " + in.Name.FamilyName)
}

func (s *scimServiceImpl) CreateUser(ctx context.Context, in apisv1.ScimUser) (*apisv1.ScimUser, error) {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return nil, turnErr
	}
	defer release()
	email := emailOf(in)
	if in.UserName == "" || email == "" {
		return nil, &ScimError{Status: http.StatusBadRequest, ScimType: scimInvalidValue, Detail: "a user needs a userName and an email, which sign-in matches them by"}
	}
	if u, err := s.known(ctx, in.ExternalID, email); err != nil || u != nil {
		if err != nil {
			return nil, err
		}
		if u.Provisioned && !u.ScimDeleted {
			return nil, &ScimError{Status: http.StatusConflict, ScimType: "uniqueness", Detail: fmt.Sprintf("the provider manages that user already, as %q", u.Name)}
		}
		u.ScimDeleted = false
		klog.Infof("SCIM takes over user %s (%s)", u.Name, email)
		return s.save(ctx, u, in, email, false)
	}
	name, err := newUserID(ctx, s.Store, "scim-")
	if err != nil {
		return nil, err
	}
	u := &model.User{Name: name, Email: email}
	info, err := s.SystemInfoService.Get(ctx)
	if err == nil {
		u.UserRoles = info.DexUserDefaultPlatformRoles
	}
	klog.Infof("SCIM provisions user %s (%s)", name, email)
	out, saveErr := s.save(ctx, u, in, email, false)
	if saveErr != nil {
		return nil, saveErr
	}
	if err == nil {
		s.joinDefaultProjects(ctx, name, info.DexUserDefaultProjects)
	}
	return out, nil
}

// users is every user but service accounts, the provider's deleted among them.
func (s *scimServiceImpl) users(ctx context.Context) ([]*model.User, error) {
	entities, err := s.Store.List(ctx, &model.User{}, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	var out []*model.User
	for _, e := range entities {
		if u := e.(*model.User); !u.Service {
			out = append(out, u)
		}
	}
	return out, nil
}

// known is the user the provider means by externalID, which stays when an
// email changes, or else by email; nil if VelaUX has neither. A masked user's
// email is not theirs, so it matches no one.
func (s *scimServiceImpl) known(ctx context.Context, externalID, email string) (*model.User, error) {
	users, err := s.users(ctx)
	if err != nil {
		return nil, err
	}
	if externalID != "" {
		for _, u := range users {
			if u.ExternalID == externalID {
				return u, nil
			}
		}
	}
	for _, u := range users {
		if !u.Masked && strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	return nil, nil
}

func (s *scimServiceImpl) joinDefaultProjects(ctx context.Context, name string, projects []model.ProjectRef) {
	if s.ProjectService == nil {
		return
	}
	for _, p := range projects {
		if _, err := s.ProjectService.AddProjectUser(ctx, p.Name, apisv1.AddProjectUserRequest{UserName: name, UserRoles: p.Roles}); err != nil {
			klog.Errorf("adding provisioned user %s to project %s: %s", name, p.Name, err.Error())
		}
	}
}

// save writes what the provider sent of u: an alias from the displayName, or
// else the name, kept when there is neither unless clearAlias; the personal
// details the settings keep; and the email and its type.
func (s *scimServiceImpl) save(ctx context.Context, u *model.User, in apisv1.ScimUser, email string, clearAlias bool) (*apisv1.ScimUser, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	users, err := s.users(ctx)
	if err != nil {
		return nil, err
	}
	for _, other := range users {
		if other.Name != u.Name && !other.Masked && strings.EqualFold(other.Email, email) {
			return nil, &ScimError{Status: http.StatusConflict, ScimType: "uniqueness", Detail: fmt.Sprintf("user %q has %s already, and sign-in finds a user by email", other.Name, email)}
		}
	}
	isNew := u.CreateTime.IsZero()
	u.Provisioned = true
	u.Email = email
	u.ScimUserName = in.UserName
	u.ExternalID = in.ExternalID
	switch alias := aliasOf(in); {
	case in.DisplayName != "":
		u.Alias, u.AliasFromName = in.DisplayName, false
	case alias != "":
		u.Alias, u.AliasFromName = alias, true
	case clearAlias:
		u.Alias, u.AliasFromName = "", false
	}
	var name apisv1.ScimName
	if in.Name != nil {
		name = *in.Name
	}
	department := ""
	if in.Enterprise != nil {
		department = in.Enterprise.Department
	}
	for field, v := range map[string]string{
		model.ScimFieldGivenName: name.GivenName, model.ScimFieldFamilyName: name.FamilyName, model.ScimFieldFormatted: name.Formatted,
		model.ScimFieldTitle: in.Title, model.ScimFieldDepartment: department,
	} {
		*u.PersonalDetail(field) = ""
		if set.Stores(field) {
			*u.PersonalDetail(field) = v
		}
	}
	u.EmailType = ""
	for _, e := range in.Emails {
		if strings.EqualFold(e.Value, email) {
			u.EmailType = e.Type
			break
		}
	}
	u.Masked = false
	if isNew {
		u.Disabled = in.Active != nil && !bool(*in.Active)
		if err := s.Store.Add(ctx, u); err != nil {
			return nil, err
		}
	} else {
		if err := s.Store.Put(ctx, u); err != nil {
			return nil, err
		}
		if in.Active != nil {
			if err := s.setActive(ctx, u, bool(*in.Active)); err != nil {
				return nil, err
			}
		}
	}
	out := toScimUser(u)
	return &out, nil
}

// setActive enables or disables the user; disabling ends every session they have.
func (s *scimServiceImpl) setActive(ctx context.Context, u *model.User, active bool) error {
	var err error
	switch {
	case active && u.Disabled:
		err = s.UserService.EnableUser(ctx, u)
	case !active && !u.Disabled:
		err = s.UserService.DisableUser(ctx, u)
	}
	if errors.Is(err, bcode.ErrLastAdmin) {
		return &ScimError{Status: http.StatusBadRequest, ScimType: scimMutability, Detail: "this is the last admin who can sign in, so they stay active"}
	}
	return err
}

func (s *scimServiceImpl) ReplaceUser(ctx context.Context, id string, in apisv1.ScimUser) (*apisv1.ScimUser, error) {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return nil, turnErr
	}
	defer release()
	u, err := s.person(ctx, id)
	if err != nil {
		return nil, err
	}
	email := emailOf(in)
	if in.UserName == "" || email == "" {
		return nil, &ScimError{Status: http.StatusBadRequest, ScimType: scimInvalidValue, Detail: "a user needs a userName and an email, which sign-in matches them by"}
	}
	return s.save(ctx, u, in, email, true)
}

func (s *scimServiceImpl) PatchUser(ctx context.Context, id string, patch apisv1.ScimPatch) (*apisv1.ScimUser, error) {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return nil, turnErr
	}
	defer release()
	u, err := s.person(ctx, id)
	if err != nil {
		return nil, err
	}
	in := toScimUser(u)
	removesDisplayName := false
	for _, op := range patch.Operations {
		if err := applyScimUserOp(&in, op); err != nil {
			return nil, err
		}
		removesDisplayName = removesDisplayName || strings.EqualFold(op.Op, scimOpRemove) && strings.EqualFold(op.Path, "displayName")
	}
	return s.save(ctx, u, in, emailOf(in), removesDisplayName)
}

// applyScimUserOp applies one PATCH operation to the attributes VelaUX keeps;
// attributes it does not keep are passed over, since providers send them all.
func applyScimUserOp(in *apisv1.ScimUser, op apisv1.ScimPatchOp) error {
	kind := strings.ToLower(op.Op)
	if kind != scimOpAdd && kind != scimOpReplace && kind != scimOpRemove {
		return scimInvalid(fmt.Sprintf("%q is not a PATCH operation", op.Op))
	}
	if op.Path == "" {
		return applyScimUserAttrs(in, kind, op)
	}
	if kind == scimOpRemove && (strings.EqualFold(op.Path, "userName") || strings.EqualFold(op.Path, "emails") || strings.EqualFold(op.Path, "active")) {
		detail := op.Path + " is required"
		if strings.EqualFold(op.Path, "active") {
			detail = "a user is always active or not, so active cannot be removed"
		}
		return &ScimError{Status: http.StatusBadRequest, ScimType: scimMutability, Detail: detail}
	}
	return setScimUserAttr(in, kind, op)
}

// applyScimUserAttrs applies a PATCH operation without a path, whose value is
// an object of attributes, one attribute at a time.
func applyScimUserAttrs(in *apisv1.ScimUser, kind string, op apisv1.ScimPatchOp) error {
	if kind == scimOpRemove {
		return &ScimError{Status: http.StatusBadRequest, ScimType: scimNoTarget, Detail: "a remove names a path"}
	}
	var attrs map[string]json.RawMessage
	if err := json.Unmarshal(op.Value, &attrs); err != nil {
		return scimInvalid("a PATCH without a path carries an object of attributes")
	}
	for path, value := range attrs {
		if err := applyScimUserOp(in, apisv1.ScimPatchOp{Op: kind, Path: path, Value: value}); err != nil {
			return err
		}
	}
	return nil
}

// scimPatchString is the string a PATCH operation of kind sets, "" for a remove.
func scimPatchString(kind string, op apisv1.ScimPatchOp) (string, error) {
	if kind == scimOpRemove {
		return "", nil
	}
	var v string
	if err := json.Unmarshal(op.Value, &v); err != nil {
		return "", scimInvalid(fmt.Sprintf("%s takes a string", op.Path))
	}
	return v, nil
}

// setScimUserAttr applies a PATCH operation of kind to the one attribute its
// path names.
func setScimUserAttr(in *apisv1.ScimUser, kind string, op apisv1.ScimPatchOp) error {
	str := func() (string, error) { return scimPatchString(kind, op) }
	name := func() *apisv1.ScimName {
		if in.Name == nil {
			in.Name = &apisv1.ScimName{}
		}
		return in.Name
	}
	var err error
	switch strings.ToLower(op.Path) {
	case "active":
		var b apisv1.ScimBool
		if err := json.Unmarshal(op.Value, &b); err != nil {
			return scimInvalid("active takes a boolean")
		}
		in.Active = &b
	case "username":
		in.UserName, err = str()
	case "externalid":
		in.ExternalID, err = str()
	case "displayname":
		in.DisplayName, err = str()
	case "name":
		if kind == scimOpRemove {
			in.Name = nil
			return nil
		}
		var n apisv1.ScimName
		if err := json.Unmarshal(op.Value, &n); err != nil {
			return scimInvalid("name takes an object")
		}
		in.Name = &n
	case "name.formatted":
		name().Formatted, err = str()
	case "name.givenname":
		name().GivenName, err = str()
	case "name.familyname":
		name().FamilyName, err = str()
	case "title":
		in.Title, err = str()
	case strings.ToLower(apisv1.ScimEnterpriseUserSchema):
		if kind == scimOpRemove {
			in.Enterprise = nil
			return nil
		}
		var e apisv1.ScimEnterpriseUser
		if err := json.Unmarshal(op.Value, &e); err != nil {
			return scimInvalid("the enterprise extension takes an object")
		}
		in.Enterprise = &e
	case strings.ToLower(apisv1.ScimEnterpriseUserSchema) + ":department":
		if in.Enterprise == nil {
			in.Enterprise = &apisv1.ScimEnterpriseUser{}
		}
		in.Enterprise.Department, err = str()
	case "emails":
		var emails []apisv1.ScimEmail
		if err := json.Unmarshal(op.Value, &emails); err != nil {
			return scimInvalid("emails takes a list of emails")
		}
		in.Emails = emails
	case `emails[type eq "work"].value`, "emails[primary eq true].value", "emails.value":
		var v string
		if v, err = str(); err == nil {
			return setScimUserEmail(in, v)
		}
	}
	return err
}

// setScimUserEmail makes v the user's one email, keeping the type it had.
func setScimUserEmail(in *apisv1.ScimUser, v string) error {
	if v == "" {
		return scimInvalid("a user keeps an email, which sign-in matches them by")
	}
	kind := "work"
	if len(in.Emails) > 0 && in.Emails[0].Type != "" {
		kind = in.Emails[0].Type
	}
	in.Emails = []apisv1.ScimEmail{{Value: v, Type: kind, Primary: true}}
	return nil
}

func (s *scimServiceImpl) DeleteUser(ctx context.Context, id string) error {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return turnErr
	}
	defer release()
	u, err := s.person(ctx, id)
	if err != nil {
		return err
	}
	if err := s.setActive(ctx, u, false); err != nil {
		return err
	}
	u.ScimDeleted = true
	set, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	switch set.Deletes() {
	case model.ScimOnDeleteClear:
		clearPersonalDetails(u)
	case model.ScimOnDeleteMask:
		clearPersonalDetails(u)
		u.Alias, u.Email, u.Masked = maskName(u.Alias), maskEmail(u.Email), true
	}
	klog.Infof("SCIM deleted user %s: disabled and kept (%s)", u.Name, set.Deletes())
	if err := s.Store.Put(ctx, u); err != nil {
		return err
	}
	return s.leaveGroups(ctx, u.Name)
}
