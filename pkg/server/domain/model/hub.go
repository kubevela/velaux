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
	RegisterModel(&Hub{}, &HubSettings{})
}

// Hub is a KubeVela control plane a portal serves, through that hub's own
// VelaUX. Its service key is kept in a Secret, never in this record.
type Hub struct {
	BaseModel
	Name  string `json:"name" gorm:"primaryKey"`
	Alias string `json:"alias,omitempty"`
	// Labels describe the hub, as key=value pairs a portal groups and filters hubs by.
	Labels   map[string]string `json:"labels,omitempty" gorm:"serializer:json"`
	URL      string            `json:"url"`
	CABundle string            `json:"caBundle,omitempty"`
}

// TableName return custom table name
func (h *Hub) TableName() string {
	return tableNamePrefix + "hub"
}

// ShortTableName return custom table name
func (h *Hub) ShortTableName() string {
	return "hub"
}

// PrimaryKey return custom primary key
func (h *Hub) PrimaryKey() string {
	return h.Name
}

// Index return custom index
func (h *Hub) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if h.Name != "" {
		index["name"] = h.Name
	}
	return index
}

// hubSettingsName is the one HubSettings record a portal keeps.
const hubSettingsName = "hubs"

// HubSettings is how a portal lays out its hubs.
type HubSettings struct {
	BaseModel
	Name string `json:"name" gorm:"primaryKey"`
	// GroupBy is the label key hubs are grouped by; empty groups none.
	GroupBy string `json:"groupBy"`
	// ReleasePath is the steps a release is deployed and promoted through.
	ReleasePath []ReleaseStep `json:"releasePath,omitempty" gorm:"serializer:json"`
}

// ReleaseStep is a step on a portal's release path: the hubs carrying every
// one of its labels, key=value, that no earlier step took.
type ReleaseStep struct {
	Name   string   `json:"name"`
	Labels []string `json:"labels"`
}

// NewHubSettings is the portal's HubSettings record, to read or write.
func NewHubSettings() *HubSettings {
	return &HubSettings{Name: hubSettingsName}
}

// TableName return custom table name
func (h *HubSettings) TableName() string {
	return tableNamePrefix + "hub_settings"
}

// ShortTableName return custom table name
func (h *HubSettings) ShortTableName() string {
	return "hub_settings"
}

// PrimaryKey return custom primary key
func (h *HubSettings) PrimaryKey() string {
	return h.Name
}

// Index return custom index
func (h *HubSettings) Index() map[string]interface{} {
	return map[string]interface{}{"name": h.Name}
}
