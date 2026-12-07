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

package model

func init() {
	RegisterModel(&PermissionSet{}, &PermissionSetGrant{})
}

// The subjects a permission set is granted to.
const (
	GrantToUser           = "user"
	GrantToGroup          = "group"
	GrantToServiceAccount = "serviceAccount"
)

// AllProjects is the project of a grant that applies in every project, and
// on the platform.
const AllProjects = "*"

// PermissionSet is a named set of permission rules, defined once and granted
// in one project or in all of them. A rule's resources name the project as
// {projectName}.
type PermissionSet struct {
	BaseModel
	Name        string           `json:"name" gorm:"primaryKey"`
	Alias       string           `json:"alias,omitempty"`
	Description string           `json:"description,omitempty"`
	BuiltIn     bool             `json:"builtIn,omitempty"`
	Rules       []PermissionRule `json:"rules" gorm:"serializer:json"`
}

// PermissionRule allows or denies actions on resources.
type PermissionRule struct {
	Resources []string `json:"resources"`
	Actions   []string `json:"actions"`
	// Effect is Allow or Deny; empty is Allow.
	Effect string `json:"effect,omitempty"`
}

// TableName return custom table name
func (p *PermissionSet) TableName() string {
	return tableNamePrefix + "permission_set"
}

// ShortTableName return custom table name
func (p *PermissionSet) ShortTableName() string {
	return "permission_set"
}

// PrimaryKey return custom primary key
func (p *PermissionSet) PrimaryKey() string {
	return p.Name
}

// Index return custom index
func (p *PermissionSet) Index() map[string]interface{} {
	index := map[string]interface{}{}
	if p.Name != "" {
		index["name"] = p.Name
	}
	return index
}

// PermissionSetGrant gives a permission set to a user, an IdP group or a
// service account, in one project or in every project (AllProjects).
type PermissionSetGrant struct {
	BaseModel
	ID          string `json:"id" gorm:"primaryKey"`
	Set         string `json:"set"`
	SubjectKind string `json:"subjectKind"`
	SubjectName string `json:"subjectName"`
	Project     string `json:"project"`
	Creator     string `json:"creator,omitempty"`
}

// TableName return custom table name
func (g *PermissionSetGrant) TableName() string {
	return tableNamePrefix + "permission_set_grant"
}

// ShortTableName return custom table name
func (g *PermissionSetGrant) ShortTableName() string {
	return "permission_set_grant"
}

// PrimaryKey return custom primary key
func (g *PermissionSetGrant) PrimaryKey() string {
	return g.ID
}

// Index return custom index. Subjects and the all-projects marker are not
// label values, so only the set is indexed.
func (g *PermissionSetGrant) Index() map[string]interface{} {
	index := map[string]interface{}{}
	if g.ID != "" {
		index["id"] = g.ID
	}
	if g.Set != "" {
		index["set"] = g.Set
	}
	return index
}
