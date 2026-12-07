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

import (
	"slices"
	"time"
)

func init() {
	RegisterModel(&ScimSecret{}, &ScimGroup{})
}

// ScimSecret is the bearer secret an identity provider sends to provision
// users and groups over SCIM. Only a hash of it is kept; the secret itself is
// shown once, when it is created.
type ScimSecret struct {
	BaseModel
	ID      string `json:"id" gorm:"primaryKey"`
	Hash    string `json:"hash"`
	Creator string `json:"creator"`
	// ExpiresAt is when the secret stops working; zero is never.
	ExpiresAt time.Time `json:"expiresAt,omitempty"`
}

// Live is whether the secret still works at now.
func (s *ScimSecret) Live(now time.Time) bool {
	return s.ExpiresAt.IsZero() || now.Before(s.ExpiresAt)
}

// TableName return custom table name
func (s *ScimSecret) TableName() string {
	return tableNamePrefix + "scim_secret"
}

// ShortTableName return custom table name
func (s *ScimSecret) ShortTableName() string {
	return "scs"
}

// PrimaryKey return custom primary key
func (s *ScimSecret) PrimaryKey() string {
	return s.ID
}

// Index return custom index
func (s *ScimSecret) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if s.ID != "" {
		index["id"] = s.ID
	}
	return index
}

// ScimGroup is a group an identity provider pushes over SCIM. Its members
// hold it in their ScimGroups.
type ScimGroup struct {
	BaseModel
	ID          string `json:"id" gorm:"primaryKey"`
	DisplayName string `json:"displayName"`
	ExternalID  string `json:"externalID,omitempty"`
	// Members are the names of the users in the group.
	Members []string `json:"members,omitempty" gorm:"serializer:json"`
}

// TableName return custom table name
func (g *ScimGroup) TableName() string {
	return tableNamePrefix + "scim_group"
}

// ShortTableName return custom table name
func (g *ScimGroup) ShortTableName() string {
	return "scg"
}

// PrimaryKey return custom primary key
func (g *ScimGroup) PrimaryKey() string {
	return g.ID
}

// Index return custom index
func (g *ScimGroup) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if g.ID != "" {
		index["id"] = g.ID
	}
	return index
}

// The personal details an admin may let SCIM keep, by their SCIM attribute.
const (
	ScimFieldGivenName  = "givenName"
	ScimFieldFamilyName = "familyName"
	ScimFieldFormatted  = "formatted"
	ScimFieldTitle      = "title"
	ScimFieldDepartment = "department"
)

// ScimFields are every personal detail SCIM can keep.
var ScimFields = []string{ScimFieldGivenName, ScimFieldFamilyName, ScimFieldFormatted, ScimFieldTitle, ScimFieldDepartment}

// What becomes of a user the provider deletes, beyond being disabled.
const (
	// ScimOnDeleteKeep keeps everything, for the user's return.
	ScimOnDeleteKeep = "keep"
	// ScimOnDeleteClear erases their personal details.
	ScimOnDeleteClear = "clear"
	// ScimOnDeleteMask erases their personal details and masks their alias and email.
	ScimOnDeleteMask = "mask"
)

// ScimSettings are what SCIM keeps of a person, and what becomes of them when
// the provider deletes them.
type ScimSettings struct {
	// StoreDetails lets SCIM keep the personal details in Fields; off, it keeps none.
	StoreDetails bool     `json:"storeDetails,omitempty"`
	Fields       []string `json:"fields,omitempty"`
	// OnDelete is one of ScimOnDeleteKeep, ScimOnDeleteClear and ScimOnDeleteMask; empty is clear.
	OnDelete string `json:"onDelete,omitempty"`
}

// Stores is whether SCIM keeps field.
func (s ScimSettings) Stores(field string) bool {
	return s.StoreDetails && slices.Contains(s.Fields, field)
}

// Deletes is OnDelete, ScimOnDeleteClear where it is unset.
func (s ScimSettings) Deletes() string {
	if s.OnDelete == "" {
		return ScimOnDeleteClear
	}
	return s.OnDelete
}
