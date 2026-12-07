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

package bcode

var (
	// ErrScimSecretInvalid is a SCIM secret that is unknown, wrong, expired or revoked
	ErrScimSecretInvalid = NewBcode(401, 32001, "the SCIM secret is invalid")
	// ErrScimSecretNotFound is a SCIM secret that does not exist
	ErrScimSecretNotFound = NewBcode(404, 32002, "the SCIM secret does not exist")
	// ErrScimSecretLimit is a SCIM secret asked for while two are live
	ErrScimSecretLimit = NewBcode(409, 32003, "two SCIM secrets are live already; revoke one before making another")
	// ErrScimSecretExpiry is a SCIM secret asked to expire in the past
	ErrScimSecretExpiry = NewBcode(400, 32004, "a SCIM secret's expiry must be in the future")
	// ErrScimBehindPortal is a SCIM secret asked for on a hub that takes its people from a Global Portal
	ErrScimBehindPortal = NewBcode(409, 32005, "this hub takes its users and groups from a Global Portal; provision the portal instead")
	// ErrScimBusy is a SCIM change made while another replica holds SCIM's turn
	ErrScimBusy = NewBcode(503, 32008, "another VelaUX replica is applying a SCIM change; try again shortly")
	// ErrScimSettingsInvalid is a SCIM setting naming a field or a deletion that does not exist
	ErrScimSettingsInvalid = NewBcode(400, 32007, "the SCIM settings name a personal detail or a deletion VelaUX does not know")
	// ErrScimSecretElsewhere is a SCIM secret used for anything but SCIM
	ErrScimSecretElsewhere = NewBcode(401, 32006, "a SCIM secret is only for the SCIM endpoints")
)
