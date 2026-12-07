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
	"encoding/json"
	"time"
)

func init() {
	RegisterModel(&ReleaseWatch{})
}

// ReleaseWatch watches an OCI repository on one of the portal's registries
// and stages a release of each new version of an addon or crate.
type ReleaseWatch struct {
	BaseModel
	Name        string          `json:"name" gorm:"primaryKey"`
	Registry    string          `json:"registry"`
	Repository  string          `json:"repository"`
	Kind        string          `json:"kind"`
	Artifact    string          `json:"artifact"`
	Range       string          `json:"range,omitempty"`
	HubRegistry string          `json:"hubRegistry"`
	Properties  json.RawMessage `json:"properties,omitempty" gorm:"serializer:json"`
	RunAs       string          `json:"runAs"`
	Interval    time.Duration   `json:"interval"`
	LastVersion string          `json:"lastVersion,omitempty"`
	LastRelease string          `json:"lastRelease,omitempty"`
	LastChecked *time.Time      `json:"lastChecked,omitempty"`
	LastError   string          `json:"lastError,omitempty"`
}

// TableName return custom table name
func (w *ReleaseWatch) TableName() string {
	return tableNamePrefix + "release_watch"
}

// ShortTableName return custom table name
func (w *ReleaseWatch) ShortTableName() string {
	return "release_watch"
}

// PrimaryKey return custom primary key
func (w *ReleaseWatch) PrimaryKey() string {
	return w.Name
}

// Index return custom index
func (w *ReleaseWatch) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if w.Name != "" {
		index["name"] = w.Name
	}
	if w.Registry != "" {
		index["registry"] = w.Registry
	}
	return index
}
