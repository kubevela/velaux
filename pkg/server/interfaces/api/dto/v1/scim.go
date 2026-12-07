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

package v1

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// SCIM schema URNs (RFC 7643, RFC 7644).
const (
	ScimUserSchema           = "urn:ietf:params:scim:schemas:core:2.0:User"
	ScimEnterpriseUserSchema = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"
	ScimListResponseSchema   = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	ScimPatchOpSchema        = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
)

// ScimUser is a SCIM user, as much of one as VelaUX keeps.
type ScimUser struct {
	Schemas     []string            `json:"schemas"`
	ID          string              `json:"id,omitempty"`
	ExternalID  string              `json:"externalId,omitempty"`
	UserName    string              `json:"userName"`
	Name        *ScimName           `json:"name,omitempty"`
	DisplayName string              `json:"displayName,omitempty"`
	Emails      []ScimEmail         `json:"emails,omitempty"`
	Active      *ScimBool           `json:"active,omitempty"`
	Title       string              `json:"title,omitempty"`
	Enterprise  *ScimEnterpriseUser `json:"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User,omitempty"`
	Meta        *ScimMeta           `json:"meta,omitempty"`
}

// ScimEnterpriseUser is the part of the enterprise User extension VelaUX may keep.
type ScimEnterpriseUser struct {
	Department string `json:"department,omitempty"`
}

// ScimSettings are what SCIM keeps of a person, and what becomes of them when the provider deletes them.
type ScimSettings struct {
	// StoreDetails lets SCIM keep the personal details in Fields.
	StoreDetails bool `json:"storeDetails"`
	// Fields are givenName, familyName, formatted, title and department.
	Fields []string `json:"fields"`
	// OnDelete is keep, clear or mask.
	OnDelete string `json:"onDelete"`
}

// ScimSettingsResponse is the settings, how many users hold each personal
// detail, and, after an update, how many each field was erased from.
type ScimSettingsResponse struct {
	ScimSettings
	Held   map[string]int `json:"held"`
	Erased map[string]int `json:"erased,omitempty"`
}

// ScimSearchRequest is a search sent as a body, to POST .search.
type ScimSearchRequest struct {
	Schemas            []string `json:"schemas,omitempty"`
	Attributes         []string `json:"attributes,omitempty"`
	ExcludedAttributes []string `json:"excludedAttributes,omitempty"`
	Filter             string   `json:"filter,omitempty"`
	StartIndex         int      `json:"startIndex,omitempty"`
	Count              int      `json:"count,omitempty"`
}

// ScimName is a user's name in parts.
type ScimName struct {
	Formatted  string `json:"formatted,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

// ScimEmail is one of a user's email addresses.
type ScimEmail struct {
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary,omitempty"`
}

// ScimMeta is a resource's type, times and location.
type ScimMeta struct {
	ResourceType string    `json:"resourceType"`
	Created      time.Time `json:"created,omitempty"`
	LastModified time.Time `json:"lastModified,omitempty"`
	Location     string    `json:"location,omitempty"`
}

// ScimBool is a SCIM boolean, which some providers send as the string "True" or "False".
type ScimBool bool

// UnmarshalJSON takes a JSON boolean or a string spelling one in any case.
func (b *ScimBool) UnmarshalJSON(data []byte) error {
	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	switch t := v.(type) {
	case bool:
		*b = ScimBool(t)
		return nil
	case string:
		switch strings.ToLower(t) {
		case "true":
			*b = true
			return nil
		case "false":
			*b = false
			return nil
		}
	}
	return fmt.Errorf("%s is not a boolean", string(data))
}

// ScimPatch is a SCIM PATCH request.
type ScimPatch struct {
	Schemas    []string      `json:"schemas"`
	Operations []ScimPatchOp `json:"Operations"`
}

// ScimPatchOp is one PATCH operation: add, replace or remove, in any case.
type ScimPatchOp struct {
	Op    string          `json:"op"`
	Path  string          `json:"path,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

// ScimListResponse is a page of resources.
type ScimListResponse struct {
	Schemas      []string      `json:"schemas"`
	TotalResults int           `json:"totalResults"`
	StartIndex   int           `json:"startIndex"`
	ItemsPerPage int           `json:"itemsPerPage"`
	Resources    []interface{} `json:"Resources"`
}

// ScimGroupSchema is the SCIM core Group schema.
const ScimGroupSchema = "urn:ietf:params:scim:schemas:core:2.0:Group"

// ScimGroup is a SCIM Group as providers send it and VelaUX returns it.
type ScimGroup struct {
	Schemas     []string     `json:"schemas,omitempty"`
	ID          string       `json:"id,omitempty"`
	ExternalID  string       `json:"externalId,omitempty"`
	DisplayName string       `json:"displayName"`
	Members     []ScimMember `json:"members,omitempty"`
	Meta        *ScimMeta    `json:"meta,omitempty"`
}

// ScimMember is one member of a SCIM Group: the user's id, and their userName to show.
type ScimMember struct {
	Value   string `json:"value"`
	Display string `json:"display,omitempty"`
	Ref     string `json:"$ref,omitempty"`
}
