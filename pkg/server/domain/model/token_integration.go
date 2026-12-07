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
	RegisterModel(&MachineAccess{}, &TokenIntegration{})
}

// machineAccessName is the one MachineAccess record a VelaUX keeps.
const machineAccessName = "machine-access"

// MachineAccess is how machines may sign in to this VelaUX.
type MachineAccess struct {
	BaseModel
	Name string `json:"name" gorm:"primaryKey"`
	// PersonalKeysOff and ServiceKeysOff refuse personal and service access
	// keys, made or used. Portal access keys are not affected.
	PersonalKeysOff bool `json:"personalKeysOff,omitempty"`
	ServiceKeysOff  bool `json:"serviceKeysOff,omitempty"`
	// Globs lets token rules match a claim by glob pattern.
	Globs bool `json:"globs,omitempty"`
	// ReadOnlyUsers and ReadOnlyGroups are whose personal and service keys
	// may only read, however much the keys' sets allow.
	ReadOnlyUsers  []string `json:"readOnlyUsers,omitempty" gorm:"serializer:json"`
	ReadOnlyGroups []string `json:"readOnlyGroups,omitempty" gorm:"serializer:json"`
}

// NewMachineAccess is the MachineAccess record, to read or write.
func NewMachineAccess() *MachineAccess {
	return &MachineAccess{Name: machineAccessName}
}

// TableName return custom table name
func (m *MachineAccess) TableName() string {
	return tableNamePrefix + "machine_access"
}

// ShortTableName return custom table name
func (m *MachineAccess) ShortTableName() string {
	return "machine_access"
}

// PrimaryKey return custom primary key
func (m *MachineAccess) PrimaryKey() string {
	return m.Name
}

// Index return custom index
func (m *MachineAccess) Index() map[string]interface{} {
	return map[string]interface{}{"name": m.Name}
}

// Kinds of token integration; each suggests the claims worth matching on.
const (
	TokenIntegrationOkta       = "okta"
	TokenIntegrationGitHub     = "github"
	TokenIntegrationKubernetes = "kubernetes"
	TokenIntegrationOIDC       = "oidc"
)

// How a token rule matches a claim.
const (
	ClaimEquals = "equals"
	ClaimPrefix = "prefix"
	// ClaimGlob matches as path.Match does, where MachineAccess.Globs allows it.
	ClaimGlob = "glob"
)

// TokenIntegration is a provider whose tokens machines sign in with, and the
// rules saying which tokens act as which service account.
type TokenIntegration struct {
	BaseModel
	Name  string `json:"name" gorm:"primaryKey"`
	Alias string `json:"alias,omitempty"`
	Type  string `json:"type"`
	// Issuer is the tokens' iss, and Audience what their aud must hold.
	Issuer   string `json:"issuer"`
	Audience string `json:"audience"`
	// JWKSURL is where the signing keys are, when not found by OIDC discovery
	// at Issuer (a cluster whose issuer is not reachable from here).
	JWKSURL string `json:"jwksURL,omitempty"`
	// CABundle is the PEM CA to trust when fetching keys; empty is the system's.
	CABundle string `json:"caBundle,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	// Installed marks an integration the install declares: changed only there.
	Installed bool `json:"installed,omitempty"`
	// Rules are checked in order; the first whose claims all match wins.
	Rules []TokenRule `json:"rules,omitempty" gorm:"serializer:json"`
}

// TokenRule is which tokens act as a service account, and what they may do.
type TokenRule struct {
	ID     string       `json:"id"`
	Claims []ClaimMatch `json:"claims"`
	// Account is the service account a matching token acts as.
	Account string `json:"account"`
	// Permissions, Rules and HubLabels are as on a service access key.
	Permissions []string         `json:"permissions"`
	Rules       []PermissionRule `json:"rules,omitempty"`
	HubLabels   []string         `json:"hubLabels,omitempty"`
	// CreatedAt is when the rule was last saved for its account; an account
	// made since is a later one of the same name, which it does not act as.
	CreatedAt time.Time `json:"createdAt"`
}

// ClaimMatch is one claim a token must carry for a rule to match.
type ClaimMatch struct {
	Claim string `json:"claim"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// TableName return custom table name
func (t *TokenIntegration) TableName() string {
	return tableNamePrefix + "token_integration"
}

// ShortTableName return custom table name
func (t *TokenIntegration) ShortTableName() string {
	return "token_integration"
}

// PrimaryKey return custom primary key
func (t *TokenIntegration) PrimaryKey() string {
	return t.Name
}

// Index return custom index
func (t *TokenIntegration) Index() map[string]interface{} {
	index := map[string]interface{}{}
	if t.Name != "" {
		index["name"] = t.Name
	}
	return index
}
