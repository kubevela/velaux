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
	RegisterModel(&Release{})
}

// Release is a change sent to a portal, staged, then deployed and promoted
// along the portal's release path a step at a time.
type Release struct {
	BaseModel
	ID string `json:"id" gorm:"primaryKey"`
	// Kind is what is released: definition.
	Kind    string          `json:"kind"`
	Type    string          `json:"type"`
	Name    string          `json:"name"`
	Version string          `json:"version"`
	Spec    json.RawMessage `json:"spec" gorm:"serializer:json"`
	State   string          `json:"state"`
	// Step is the step last deployed or promoted to, -1 while only staged.
	Step      int                 `json:"step"`
	Steps     []ReleaseStepStatus `json:"steps" gorm:"serializer:json"`
	Conflicts []ReleaseConflict   `json:"conflicts" gorm:"serializer:json"`
	StagedBy  string              `json:"stagedBy"`
	// Watch is the release watch that staged it, or whose version a person did.
	Watch string `json:"watch,omitempty"`
}

// ReleaseStepStatus is a step on the path as the release found it: its hubs
// and how each went, or would go before the step is reached.
type ReleaseStepStatus struct {
	Name   string       `json:"name"`
	Labels []string     `json:"labels"`
	Hubs   []ReleaseHub `json:"hubs"`
}

// ReleaseHub is one hub's part in a release step.
type ReleaseHub struct {
	Hub     string   `json:"hub"`
	Result  string   `json:"result,omitempty"`
	Differs []string `json:"differs,omitempty"`
	Error   string   `json:"error,omitempty"`
	// Applied is set once the release was applied, rather than checked, there.
	Applied bool   `json:"applied,omitempty"`
	By      string `json:"by,omitempty"`
	// Skipped is why the hub is never released to: a KubeVela older than
	// 1.12, or one not known yet.
	Skipped string `json:"skipped,omitempty"`
}

// ReleaseConflict is something that blocks a release until acknowledged.
type ReleaseConflict struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Hub  string `json:"hub,omitempty"`
	// Step is the step it blocks, or -1 for every step.
	Step           int        `json:"step"`
	Detail         string     `json:"detail"`
	AcknowledgedBy string     `json:"acknowledgedBy,omitempty"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
}

// TableName return custom table name
func (r *Release) TableName() string {
	return tableNamePrefix + "release"
}

// ShortTableName return custom table name
func (r *Release) ShortTableName() string {
	return "release"
}

// PrimaryKey return custom primary key
func (r *Release) PrimaryKey() string {
	return r.ID
}

// Index return custom index
func (r *Release) Index() map[string]interface{} {
	index := map[string]interface{}{}
	if r.ID != "" {
		index["id"] = r.ID
	}
	if r.Name != "" {
		index["name"] = r.Name
	}
	if r.Type != "" {
		index["type"] = r.Type
	}
	if r.Watch != "" {
		index["watch"] = r.Watch
	}
	return index
}
