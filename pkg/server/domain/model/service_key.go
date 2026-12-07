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
	RegisterModel(&ServiceKey{})
}

// ServiceKeyScopePortal is a Portal Access Key: it lets a Global Portal call
// this VelaUX, acting for whoever the portal proves is signed in.
const ServiceKeyScopePortal = "portal"

// ServiceKeyScopePersonal is a Personal Access Key: it acts as the user who
// made it, doing only what its permissions name.
const ServiceKeyScopePersonal = "personal"

// ServiceKeyScopeService is a Service Access Key: it acts as a service account,
// doing only what its permissions name.
const ServiceKeyScopeService = "service"

// What a personal or service key may do; it names at least one.
const (
	// KeyReadApplications reads applications: this VelaUX's, or through a
	// Global Portal, its hubs'.
	KeyReadApplications = "applications:read"
	// KeyReadProjects reads projects, but not their members, configs or secrets.
	KeyReadProjects = "projects:read"
	// KeyReadClusters reads clusters.
	KeyReadClusters = "clusters:read"
	// KeyReadDefinitions reads definitions.
	KeyReadDefinitions = "definitions:read"
	// KeyReadAddons reads addons and which are enabled, but not their status, which holds their args.
	KeyReadAddons = "addons:read"
	// KeyJoinHubs mints join tokens on a Global Portal.
	KeyJoinHubs = "hubs:join"
	// KeyWriteDefinitions applies a global definition's spec, on a hub or
	// through a Global Portal.
	KeyWriteDefinitions = "definitions:write"
	// KeyReadHubs lists and reads a Global Portal's hubs.
	KeyReadHubs = "hubs:read"
	// KeyWriteHubs adds and edits a Global Portal's hubs.
	KeyWriteHubs = "hubs:write"
	// KeyDeleteHubs removes a Global Portal's hubs.
	KeyDeleteHubs = "hubs:delete"
)

// KeyPermissions is every permission a key may hold, in the order they are kept.
var KeyPermissions = []string{KeyReadApplications, KeyReadProjects, KeyReadClusters, KeyReadDefinitions, KeyReadAddons,
	KeyWriteDefinitions, KeyJoinHubs, KeyReadHubs, KeyWriteHubs, KeyDeleteHubs}

// KeyOnHubs is the permissions a key may hold on a hub as well as a portal:
// each acts on what every VelaUX holds.
var KeyOnHubs = []string{KeyReadApplications, KeyReadProjects, KeyReadClusters, KeyReadDefinitions, KeyReadAddons, KeyWriteDefinitions}

// ServiceKey is a credential an admin mints for a machine. Only a hash of its
// secret is kept; the key itself is shown once, when it is created.
type ServiceKey struct {
	BaseModel
	ID        string    `json:"id" gorm:"primaryKey"`
	Name      string    `json:"name"`
	Scope     string    `json:"scope"`
	Hash      string    `json:"hash"`
	Creator   string    `json:"creator"`
	ExpiresAt time.Time `json:"expiresAt,omitempty"`
	// AllowedFrom is the networks (CIDRs) the key may be used from; empty is any.
	AllowedFrom []string `json:"allowedFrom,omitempty" gorm:"serializer:json"`
	// Account is the service account a service key acts as.
	Account string `json:"account,omitempty"`
	// Permissions is the permission sets a personal or service key is held to.
	Permissions []string `json:"permissions,omitempty" gorm:"serializer:json"`
	// Rules is a personal or service key's own rules, held to as one more set.
	Rules []PermissionRule `json:"rules,omitempty" gorm:"serializer:json"`
	// HubLabels limits a personal or service key to a portal's hubs carrying every one of these
	// key=value labels; empty is every hub.
	HubLabels []string `json:"hubLabels,omitempty" gorm:"serializer:json"`
	// RotatedTo is the key that replaced this one, once it has been rotated.
	RotatedTo string `json:"rotatedTo,omitempty"`
}

// TableName return custom table name
func (k *ServiceKey) TableName() string {
	return tableNamePrefix + "service_key"
}

// ShortTableName return custom table name
func (k *ServiceKey) ShortTableName() string {
	return "svk"
}

// PrimaryKey return custom primary key
func (k *ServiceKey) PrimaryKey() string {
	return k.ID
}

// Index return custom index
func (k *ServiceKey) Index() map[string]interface{} {
	index := make(map[string]interface{})
	if k.ID != "" {
		index["id"] = k.ID
	}
	if k.Scope != "" {
		index["scope"] = k.Scope
	}
	return index
}
