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

package model

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/form3tech-oss/jwt-go"
)

func init() {
	RegisterModel(&User{})
	RegisterModel(&ProjectUser{})
	RegisterModel(&Role{})
	RegisterModel(&Permission{})
	RegisterModel(&PermissionTemplate{})
}

// DefaultAdminUserAlias default admin user alias
const DefaultAdminUserAlias = "Administrator"

// RoleAdmin admin role
const RoleAdmin = "admin"

// User is the model of user
type User struct {
	BaseModel
	Name          string    `json:"name" gorm:"primaryKey"`
	Email         string    `json:"email"`
	Alias         string    `json:"alias,omitempty"`
	Password      string    `json:"password,omitempty"`
	Disabled      bool      `json:"disabled"`
	LastLoginTime time.Time `json:"lastLoginTime,omitempty" gorm:"default:'2020-01-01'"`
	// UserRoles binding the platform level roles
	UserRoles []string `json:"userRoles" gorm:"serializer:json"`
	DexSub    string   `json:"dexSub,omitempty"`
	// SignIn is how the user last signed in: SignInPassword, or "sso:" and
	// the Dex connector.
	SignIn string `json:"signIn,omitempty"`
	// GroupPlatformRoles are the platform roles the user holds through their
	// identity provider groups, kept in step at every sign-in.
	GroupPlatformRoles []string `json:"groupPlatformRoles,omitempty" gorm:"serializer:json"`
	// Groups are the user's groups, which permission set grants to a group and
	// group platform roles read: SignInGroups, then any ScimGroups not among them.
	Groups []string `json:"groups,omitempty" gorm:"serializer:json"`
	// SignInGroups are the IdP groups the user was in at their last sign-in.
	SignInGroups []string `json:"signInGroups,omitempty" gorm:"serializer:json"`
	// ScimGroups are the groups an identity provider put the user in over
	// SCIM, here or, on a hub, through its Global Portal.
	ScimGroups []string `json:"scimGroups,omitempty" gorm:"serializer:json"`
	// Service marks a service account: a user for machines, with no password
	// or email, that never signs in and acts only through Service Access Keys.
	Service bool `json:"service,omitempty"`
	// FromPortal marks a service account this hub made for its Global Portal's
	// account of the same name.
	FromPortal bool `json:"fromPortal,omitempty"`
	// ViaPortal marks a person this hub made, with no roles, when they first
	// came through its Global Portal.
	ViaPortal bool `json:"viaPortal,omitempty"`
	// Installed marks a service account the install declares, for its token
	// integrations' rules to act as.
	Installed bool `json:"installed,omitempty"`
	// RetiredByInstall marks an installed account disabled because the install
	// stopped naming it, the only disable the install undoes.
	RetiredByInstall bool `json:"retiredByInstall,omitempty"`
	// CallLimit is this user's own limit on calls, in place of the server's; nil is the server's.
	CallLimit *CallLimit `json:"callLimit,omitempty" gorm:"serializer:json"`
	// TokenGeneration is the generation of the user's tokens: only tokens issued at the
	// current generation are accepted, so raising it ends every session.
	TokenGeneration int64 `json:"tokenGeneration,omitempty" gorm:"default:0"`
	// Provisioned marks a user an identity provider manages over SCIM.
	Provisioned bool `json:"provisioned,omitempty"`
	// ScimUserName and ExternalID are the provider's userName and id for a provisioned user.
	ScimUserName string `json:"scimUserName,omitempty"`
	ExternalID   string `json:"externalID,omitempty"`
	// ScimDeleted marks a provisioned user the provider deleted: disabled and kept, but gone from SCIM.
	ScimDeleted bool `json:"scimDeleted,omitempty"`
	// The personal details SCIM keeps of a provisioned user, each only where ScimSettings lets it.
	GivenName     string `json:"givenName,omitempty"`
	FamilyName    string `json:"familyName,omitempty"`
	FormattedName string `json:"formattedName,omitempty"`
	Title         string `json:"title,omitempty"`
	Department    string `json:"department,omitempty"`
	// EmailType is the provider's type for Email, such as work.
	EmailType string `json:"emailType,omitempty"`
	// AliasFromName is an Alias SCIM made from the user's name, which the provider gave no displayName for.
	AliasFromName bool `json:"aliasFromName,omitempty"`
	// Masked is a user the provider deleted whose alias and email are masked: who they were is not kept.
	Masked bool `json:"masked,omitempty"`
}

// PersonalDetail is where the user keeps one of ScimFields; nil for any other name.
func (u *User) PersonalDetail(field string) *string {
	switch field {
	case ScimFieldGivenName:
		return &u.GivenName
	case ScimFieldFamilyName:
		return &u.FamilyName
	case ScimFieldFormatted:
		return &u.FormattedName
	case ScimFieldTitle:
		return &u.Title
	case ScimFieldDepartment:
		return &u.Department
	}
	return nil
}

// CallLimit is how often a caller may call: PerSecond calls a second, in
// bursts of up to Burst. A PerSecond of 0 is no limit.
type CallLimit struct {
	PerSecond float64 `json:"perSecond"`
	Burst     int     `json:"burst"`
}

const (
	// SignInPassword is a sign-in with a password, VelaUX's own or Dex's password database.
	SignInPassword = "password"
	// SignInSSO is a sign-in through one of Dex's connectors.
	SignInSSO = "sso"
)

// TableName return custom table name
func (u *User) TableName() string {
	return tableNamePrefix + "user"
}

// ShortTableName return custom table name
func (u *User) ShortTableName() string {
	return "usr"
}

// PrimaryKey return custom primary key
func (u *User) PrimaryKey() string {
	return u.Name
}

// Index return custom index
func (u *User) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if u.Name != "" {
		index["name"] = u.Name
	}
	if u.Email != "" {
		index["email"] = u.Email
	}
	if u.DexSub != "" {
		index["dexSub"] = u.DexSub
	}
	return index
}

// IsAdmin return if the user have admin role
func (u *User) IsAdmin() bool {
	for _, role := range u.UserRoles {
		if role == RoleAdmin {
			return true
		}
	}
	return false
}

// ProjectUser is the model of user in project
type ProjectUser struct {
	BaseModel
	Username    string `json:"username" gorm:"primaryKey"`
	ProjectName string `json:"projectName" gorm:"primaryKey"`
	// UserRoles binding the project level roles
	UserRoles []string `json:"userRoles" gorm:"serializer:json"`
	// GroupRoles are the UserRoles the user holds through their identity
	// provider groups, kept in step at every sign-in.
	GroupRoles []string `json:"groupRoles,omitempty" gorm:"serializer:json"`
}

// TableName return custom table name
func (u *ProjectUser) TableName() string {
	return tableNamePrefix + "project_user"
}

// ShortTableName return custom table name
func (u *ProjectUser) ShortTableName() string {
	return "pusr"
}

// PrimaryKey return custom primary key
func (u *ProjectUser) PrimaryKey() string {
	return fmt.Sprintf("%s-%s", u.ProjectName, u.Username)
}

// Index return custom index
func (u *ProjectUser) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if u.Username != "" {
		index["username"] = u.Username
	}
	if u.ProjectName != "" {
		index["projectName"] = u.ProjectName
	}
	return index
}

// CustomClaims is the custom claims
type CustomClaims struct {
	Username  string `json:"username"`
	GrantType string `json:"grantType"`
	// Via is how the session signed in, SignInPassword or SignInSSO.
	Via string `json:"via,omitempty"`
	// SignedInAt is when the session signed in, kept through refresh.
	SignedInAt int64 `json:"signedInAt,omitempty"`
	// Generation is the user's TokenGeneration when the token was issued.
	Generation int64 `json:"generation,omitempty"`
	jwt.StandardClaims
}

// SignedInVia is how the session signed in; a token that does not say
// signed in with a password.
func (c *CustomClaims) SignedInVia() string {
	if c.Via == "" {
		return SignInPassword
	}
	return c.Via
}

// SignInTime is when the session signed in; a token that does not say
// signed in when it became valid, as refresh tokens are never reissued.
func (c *CustomClaims) SignInTime() int64 {
	if c.SignedInAt == 0 {
		return c.NotBefore
	}
	return c.SignedInAt
}

// Role is a model for a new RBAC mode.
type Role struct {
	BaseModel
	Name        string   `json:"name" gorm:"primaryKey"`
	Alias       string   `json:"alias"`
	Project     string   `json:"project,omitempty" gorm:"primaryKey"`
	Permissions []string `json:"permissions" gorm:"serializer:json"`
}

// Permission is a model for a new RBAC mode.
type Permission struct {
	BaseModel
	Name      string   `json:"name" gorm:"primaryKey"`
	Alias     string   `json:"alias"`
	Project   string   `json:"project,omitempty" gorm:"primaryKey"`
	Resources []string `json:"resources" gorm:"serializer:json"`
	Actions   []string `json:"actions" gorm:"serializer:json"`
	// Effect option values: Allow,Deny
	Effect    string     `json:"effect"`
	Principal *Principal `json:"principal,omitempty" gorm:"serializer:json"`
	Condition *Condition `json:"condition,omitempty" gorm:"serializer:json"`
}

// Principal is a model for a new RBAC mode.
type Principal struct {
	// Type options: User or Role
	Type  string   `json:"type"`
	Names []string `json:"names"`
}

// Condition is a model for a new RBAC mode.
type Condition struct {
}

// TableName return custom table name
func (r *Role) TableName() string {
	return tableNamePrefix + "role"
}

// ShortTableName return custom table name
func (r *Role) ShortTableName() string {
	return "role"
}

// PrimaryKey return custom primary key
func (r *Role) PrimaryKey() string {
	if r.Project == "" {
		return r.Name
	}
	return fmt.Sprintf("%s-%s", r.Project, r.Name)
}

// Index return custom index
func (r *Role) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if r.Name != "" {
		index["name"] = r.Name
	}
	if r.Project != "" {
		index["project"] = r.Project
	}
	return index
}

// TableName return custom table name
func (p *Permission) TableName() string {
	return tableNamePrefix + "perm"
}

// ShortTableName return custom table name
func (p *Permission) ShortTableName() string {
	return "perm"
}

// PrimaryKey return custom primary key
func (p *Permission) PrimaryKey() string {
	if p.Project == "" {
		return p.Name
	}
	return fmt.Sprintf("%s-%s", p.Project, p.Name)
}

// Index return custom index
func (p *Permission) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if p.Name != "" {
		index["name"] = p.Name
	}
	if p.Project != "" {
		index["project"] = p.Project
	}
	if p.Principal != nil && p.Principal.Type != "" {
		index["principal.type"] = p.Principal.Type
	}
	return index
}

// PermissionTemplate is a model for a new RBAC mode.
type PermissionTemplate struct {
	BaseModel
	Name  string `json:"name" gorm:"primaryKey"`
	Alias string `json:"alias"`
	// Scope options: project or platform
	Scope     string     `json:"scope"`
	Resources []string   `json:"resources" gorm:"serializer:json"`
	Actions   []string   `json:"actions" gorm:"serializer:json"`
	Effect    string     `json:"effect"`
	Condition *Condition `json:"condition,omitempty" gorm:"serializer:json"`
}

// TableName return custom table name
func (p *PermissionTemplate) TableName() string {
	return tableNamePrefix + "perm_temp"
}

// ShortTableName return custom table name
func (p *PermissionTemplate) ShortTableName() string {
	return "perm_temp"
}

// PrimaryKey return custom primary key
func (p *PermissionTemplate) PrimaryKey() string {
	return p.Name
}

// Index return custom index
func (p *PermissionTemplate) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if p.Name != "" {
		index["name"] = p.Name
	}
	if p.Scope != "" {
		index["scope"] = p.Scope
	}
	return index
}

// SetSignInGroups records the groups the user signed in with.
func (u *User) SetSignInGroups(groups []string) {
	u.SignInGroups = groups
	u.Groups = u.allGroups()
}

// SetScimGroups records the groups an identity provider put the user in over SCIM.
func (u *User) SetScimGroups(groups []string) {
	// Groups kept before either source was recorded came from sign-in.
	if len(u.SignInGroups) == 0 && len(u.ScimGroups) == 0 {
		u.SignInGroups = u.Groups
	}
	u.ScimGroups = append([]string(nil), groups...)
	sort.Strings(u.ScimGroups)
	u.Groups = u.allGroups()
}

func (u *User) allGroups() []string {
	all := append([]string(nil), u.SignInGroups...)
	for _, g := range u.ScimGroups {
		if !slices.Contains(all, g) {
			all = append(all, g)
		}
	}
	return all
}
