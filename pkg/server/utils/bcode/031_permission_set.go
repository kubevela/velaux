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

// ErrPermissionSetNotFound means no permission set has the name given.
var ErrPermissionSetNotFound = NewBcode(404, 31001, "the permission set does not exist")

// ErrPermissionSetExists means a permission set already has the name given.
var ErrPermissionSetExists = NewBcode(400, 31002, "a permission set with this name already exists")

// ErrInvalidPermissionSet means a permission set lacks a name or a rule, or a
// rule lacks resources or actions.
var ErrInvalidPermissionSet = NewBcode(400, 31003, "a permission set needs a name and rules, each with resources and actions")

// ErrPermissionSetBuiltIn means a built-in permission set was to be changed.
var ErrPermissionSetBuiltIn = NewBcode(400, 31004, "a built-in permission set cannot be changed or deleted")

// ErrPermissionSetGranted means a permission set still granted was to be deleted.
var ErrPermissionSetGranted = NewBcode(400, 31005, "the permission set is still granted; revoke its grants first")

// ErrInvalidGrant means a grant names no project, or a subject that is not a
// user, group or service account.
var ErrInvalidGrant = NewBcode(400, 31006, "a grant needs a project, or * for every project, and a user, group or service account")

// ErrGrantNotFound means the set has no grant with the ID given.
var ErrGrantNotFound = NewBcode(404, 31007, "the grant does not exist")

// ErrSubjectNotFound means no user or service account has the name given.
var ErrSubjectNotFound = NewBcode(404, 31008, "no user or service account has this name")

// ErrKeyNotLimited means a key that carries the user it names, a portal's, is no subject for checking access.
var ErrKeyNotLimited = NewBcode(400, 31010, "a Global Portal's key acts for the user each call names; check that user's access instead")

// ErrKeySetMissing means a key names a permission set this hub does not hold.
var ErrKeySetMissing = NewBcode(403, 31009, "this key names a permission set this hub does not hold; create it here, or take it off the key")
