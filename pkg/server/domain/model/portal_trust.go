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
	RegisterModel(&PortalTrust{}, &JoinToken{})
}

// portalTrustName is the one PortalTrust record a hub keeps.
const portalTrustName = "portal"

// PortalTrust is how a hub tells who a portal is calling for: a user's
// sign-in token from a login provider it trusts, or, for the portal's own
// local users, a token the portal signed.
type PortalTrust struct {
	BaseModel
	Name string `json:"name" gorm:"primaryKey"`
	// Issuer is the login provider whose ID tokens the hub accepts, and
	// Audience the client ID they are issued to (the portal's).
	Issuer   string `json:"issuer,omitempty"`
	Audience string `json:"audience,omitempty"`
	// PortalKey is the portal's Ed25519 public key, base64, for its own users.
	PortalKey string `json:"portalKey,omitempty"`
	// AllowNames lets a portal name a user without proving who they are.
	AllowNames bool `json:"allowNames,omitempty"`
	// PortalRoles is which platform roles the hub takes on the portal's own
	// word: none (empty), PortalRolesView or PortalRolesAll.
	PortalRoles string `json:"portalRoles,omitempty"`
	// PortalProjectRoles is which project roles the hub takes from the
	// portal's groups: none (empty), PortalRolesView or PortalRolesAll.
	PortalProjectRoles string `json:"portalProjectRoles,omitempty"`
	// JobIssuers are the CI providers whose job tokens the hub checks itself,
	// for jobs the portal signs in.
	JobIssuers []JobIssuer `json:"jobIssuers,omitempty" gorm:"serializer:json"`
	// JobAccounts are the service accounts the portal may say such a job acts as.
	JobAccounts []string `json:"jobAccounts,omitempty" gorm:"serializer:json"`
	// AllowedConnectors are the portal's sign-in connectors whose users the
	// hub takes, "local" for the portal's own password users; empty is any.
	AllowedConnectors []string `json:"allowedConnectors,omitempty" gorm:"serializer:json"`
	// RequiredGroups are the groups, one of which a person the portal signs
	// in must be in for the hub to take them; empty is anyone.
	RequiredGroups []string `json:"requiredGroups,omitempty" gorm:"serializer:json"`
	// JoinedPortal is the portal this hub joined with a join token, and
	// JoinedWith that token's hash: it joins again only with another token.
	JoinedPortal string `json:"joinedPortal,omitempty"`
	JoinedWith   string `json:"joinedWith,omitempty"`
	// JoinedKey is the service key this hub made for the portal at that join,
	// dropped at the next.
	JoinedKey string `json:"joinedKey,omitempty"`
}

// JobIssuer is a CI provider whose job tokens a hub accepts through its portal.
type JobIssuer struct {
	Issuer   string `json:"issuer"`
	Audience string `json:"audience"`
}

// What platform roles a hub takes on its portal's own word, for a user the
// portal signs for rather than one its login provider proves.
const (
	// PortalRolesView takes roles that only list and view definitions,
	// clusters, targets, addons and projects, none of which hold secrets.
	PortalRolesView = "view"
	// PortalRolesAll takes every platform role, admin among them.
	PortalRolesAll = "all"
)

// JoinToken lets one hub add itself to a portal, once, until it ends; it is
// deleted when used. Only a hash of its secret is kept.
type JoinToken struct {
	BaseModel
	ID        string    `json:"id" gorm:"primaryKey"`
	Hash      string    `json:"hash"`
	Creator   string    `json:"creator"`
	ExpiresAt time.Time `json:"expiresAt"`
	// HubLabels are labels a hub joining with it must carry: those of the
	// key that minted it.
	HubLabels []string `json:"hubLabels,omitempty" gorm:"serializer:json"`
	// Hub and URL, when set, are the only name and address a hub may join
	// with it.
	Hub string `json:"hub,omitempty"`
	URL string `json:"url,omitempty"`
}

// TableName return custom table name
func (j *JoinToken) TableName() string {
	return tableNamePrefix + "join_token"
}

// ShortTableName return custom table name
func (j *JoinToken) ShortTableName() string {
	return "join_token"
}

// PrimaryKey return custom primary key
func (j *JoinToken) PrimaryKey() string {
	return j.ID
}

// Index return custom index
func (j *JoinToken) Index() map[string]interface{} {
	return map[string]interface{}{"id": j.ID}
}

// NewPortalTrust is the hub's PortalTrust record, to read or write.
func NewPortalTrust() *PortalTrust {
	return &PortalTrust{Name: portalTrustName}
}

// TableName return custom table name
func (p *PortalTrust) TableName() string {
	return tableNamePrefix + "portal_trust"
}

// ShortTableName return custom table name
func (p *PortalTrust) ShortTableName() string {
	return "portal_trust"
}

// PrimaryKey return custom primary key
func (p *PortalTrust) PrimaryKey() string {
	return p.Name
}

// Index return custom index
func (p *PortalTrust) Index() map[string]interface{} {
	return map[string]interface{}{"name": p.Name}
}
