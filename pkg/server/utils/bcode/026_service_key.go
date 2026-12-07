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
	// ErrServiceKeyInvalid is a service key that is unknown, wrong, expired or revoked
	ErrServiceKeyInvalid = NewBcode(401, 26001, "the service key is invalid")
	// ErrServiceKeyScope is a service key asked for with a scope that does not exist
	ErrServiceKeyScope = NewBcode(400, 26002, "the service key scope is not supported")
	// ErrActAsRequired is a request with a service key that names no user to act as
	ErrActAsRequired = NewBcode(401, 26003, "a request with a service key must carry the identity of the user it is for")
	// ErrActAsName is a request with a service key acting as a user who does not exist, under a name no user may have
	ErrActAsName = NewBcode(400, 26027, "the user a service key acts as has a name no user may have")
	// ErrServiceKeyNotFound is a service key that does not exist
	ErrServiceKeyNotFound = NewBcode(404, 26004, "the service key does not exist")
	// ErrServiceKeyAllowedFrom is a network a key is limited to that is not a CIDR or an address
	ErrServiceKeyAllowedFrom = NewBcode(400, 26005, "each network a service key is limited to must be a CIDR or an IP address")
	// ErrServiceKeyExpiry is a key asked to live longer than any key may
	ErrServiceKeyExpiry = NewBcode(400, 26006, "a service key may live at most 90 days; rotate it before then")
	// ErrServiceKeyRotated is a key rotated already, which has a replacement
	ErrServiceKeyRotated = NewBcode(409, 26007, "the service key has been rotated already; use its replacement")
	// ErrIdentityRequired is a portal call that does not prove who it is for
	ErrIdentityRequired = NewBcode(401, 26008, "a request with a service key must carry the user's identity token")
	// ErrIdentityInvalid is an identity token the hub cannot verify, or one that has ended
	ErrIdentityInvalid = NewBcode(401, 26009, "the user's identity token is not one this hub trusts; sign in again")
	// ErrPortalTrustInvalid is a portal trust setting that cannot be used
	ErrPortalTrustInvalid = NewBcode(400, 26011, "the portal trust needs https issuers with their audiences, a base64 Ed25519 portal key, and, for jobs, service accounts or names a new one may have")
	// ErrServiceKeyPermissions is a key asked for with permissions or labels it cannot have
	ErrServiceKeyPermissions = NewBcode(400, 26015, "a personal or service access key names the permission sets it is limited to, such as applications-read (or applications:read), and on a Global Portal the hubs-* sets and any hub labels as key=value; a portal access key names neither")
	// ErrServiceKeyAction is a key used for something none of its permission sets allows
	ErrServiceKeyAction = NewBcode(403, 26016, "none of this key's permission sets allows that")
	// ErrServiceKeyAccount is a key naming an account it cannot act as
	ErrServiceKeyAccount = NewBcode(400, 26019, "a service access key names a service account made on this VelaUX, and only a service access key names one")
	// ErrIdentityJobAccount is a CI job the portal maps to an account this hub does not let it map jobs to
	ErrIdentityJobAccount = NewBcode(403, 26023, "the Global Portal maps this CI job to an account this hub does not let it act as: a hub admin can allow the account under the hub's portal trust")
	// ErrIdentityNameTaken is a portal service account whose name a hub user of its own has
	ErrIdentityNameTaken = NewBcode(403, 26020, "this hub has a user of its own with the Global Portal service account's name; rename one of them")
	// ErrServiceKeysOff is a service key made or used where service keys are switched off
	ErrServiceKeysOff = NewBcode(403, 26022, "service access keys are switched off here; machines sign in through token integrations")
	// ErrPersonalKeysOff is a personal key made or used where personal keys are switched off
	ErrPersonalKeysOff = NewBcode(403, 26026, "personal access keys are switched off here")
	// ErrServiceKeyHubLabels is a key used on a hub outside its labels
	ErrServiceKeyHubLabels = NewBcode(403, 26017, "this service key only manages hubs carrying its labels")
	// ErrIdentityConnector is a portal sign-in through a login provider this hub does not take
	ErrIdentityConnector = NewBcode(403, 26018, "this hub does not take sign-ins from the login provider you used")
	// ErrPortalTrustSetByInstall is a change to the portal trust lists the install sets
	ErrPortalTrustSetByInstall = NewBcode(400, 26024, "the login providers and groups this hub takes are set by the install; change them there")
	// ErrIdentityGroups is a portal sign-in by someone in none of the groups this hub requires
	ErrIdentityGroups = NewBcode(403, 26025, "this hub takes only members of certain groups, and you are in none of them")
	// ErrIdentityNoEmail is a portal user with no email, which hubs know people by
	ErrIdentityNoEmail = NewBcode(400, 26012, "your account has no email address, and hubs know people by email; ask an admin to add one")
	// ErrIdentityExpired is a portal user whose sign-in can no longer be renewed
	ErrIdentityExpired = NewBcode(401, 26013, "your sign-in has ended; sign in again to read hubs")
)
