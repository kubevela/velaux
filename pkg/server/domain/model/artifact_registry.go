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
	RegisterModel(&ArtifactRegistry{})
}

// ArtifactRegistry is an OCI registry a portal watches for new versions. Its
// credentials are kept in a Secret, never in this record.
type ArtifactRegistry struct {
	BaseModel
	Name string `json:"name" gorm:"primaryKey"`
	// URL is oci://host, optionally with a path the watched repositories sit under.
	URL       string `json:"url"`
	PlainHTTP bool   `json:"plainHTTP,omitempty"`
	Insecure  bool   `json:"insecure,omitempty"`
}

// TableName return custom table name
func (r *ArtifactRegistry) TableName() string {
	return tableNamePrefix + "artifact_registry"
}

// ShortTableName return custom table name
func (r *ArtifactRegistry) ShortTableName() string {
	return "artifact_registry"
}

// PrimaryKey return custom primary key
func (r *ArtifactRegistry) PrimaryKey() string {
	return r.Name
}

// Index return custom index
func (r *ArtifactRegistry) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if r.Name != "" {
		index["name"] = r.Name
	}
	return index
}
