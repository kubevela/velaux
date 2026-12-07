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

import "time"

func init() {
	RegisterModel(&LastUse{})
}

// LastUse is when and by whom a credential was last used. It is kept apart
// from the credential's own record, so recording a use never writes over a
// change an admin makes to the credential at the same time.
type LastUse struct {
	BaseModel
	// Name is Kind and ID joined by a dash.
	Name string `json:"name" gorm:"primaryKey"`
	// Kind is the kind of credential: LastUseServiceKey, LastUseTokenIntegration or LastUseScimSecret.
	Kind string `json:"kind"`
	// ID is the credential's ID, or a token integration's name.
	ID string    `json:"id"`
	At time.Time `json:"at"`
	// By is where the credential was used from, or the subject of the token signed in with.
	By string `json:"by"`
}

// The kinds of credential whose use is recorded.
const (
	LastUseServiceKey       = "servicekey"
	LastUseTokenIntegration = "tokenintegration"
	LastUseScimSecret       = "scimsecret"
)

// LastUseName is the name of the record of a credential's last use.
func LastUseName(kind, id string) string {
	return kind + "-" + id
}

// TableName return custom table name
func (l *LastUse) TableName() string {
	return tableNamePrefix + "last_use"
}

// ShortTableName return custom table name
func (l *LastUse) ShortTableName() string {
	return "last_use"
}

// PrimaryKey return custom primary key
func (l *LastUse) PrimaryKey() string {
	return l.Name
}

// Index return custom index
func (l *LastUse) Index() map[string]interface{} {
	index := map[string]interface{}{}
	if l.Name != "" {
		index["name"] = l.Name
	}
	if l.Kind != "" {
		index["kind"] = l.Kind
	}
	return index
}
