/*
Copyright 2021 The KubeVela Authors.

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
	// ErrUnsupportedLoginType is the error of unsupported login type
	ErrUnsupportedLoginType = NewBcode(401, 12001, "the login type is not supported")
	// ErrTokenExpired is the error of token expired
	ErrTokenExpired = NewBcode(401, 12002, "the token is expired")
	// ErrTokenNotValidYet is the error of token not valid yet
	ErrTokenNotValidYet = NewBcode(401, 12003, "the token is not valid yet")
	// ErrTokenInvalid is the error of token invalid
	ErrTokenInvalid = NewBcode(401, 12004, "the token is invalid")
	// ErrTokenMalformed is the error of token malformed
	ErrTokenMalformed = NewBcode(403, 12005, "the token is malformed")
	// ErrNotAuthorized is the error of not authorized
	ErrNotAuthorized = NewBcode(401, 12006, "the user is not authorized")
	// ErrNotAccessToken is the error of not access token
	ErrNotAccessToken = NewBcode(401, 12007, "the token is not an access token")
	// ErrInvalidLoginRequest is the error of invalid login request
	ErrInvalidLoginRequest = NewBcode(400, 12008, "the login request is invalid")
	// ErrInvalidDexConfig is the error of invalid dex config
	ErrInvalidDexConfig = NewBcode(400, 12009, "the dex config is invalid")
	// ErrRefreshTokenExpired is the error of refresh token expired
	ErrRefreshTokenExpired = NewBcode(400, 12010, "the refresh token is expired")
	// ErrNoDexConnector is the error of no dex connector
	ErrNoDexConnector = NewBcode(400, 12011, "there is no dex connector")
	// ErrAdminAlreadyConfigured is the error of admin user is already configured
	ErrAdminAlreadyConfigured = NewBcode(400, 12012, "admin user is already configured")
	// ErrSessionEnded is the error of a token whose session has ended: its user was deleted,
	// changed password or roles, or logged out
	ErrSessionEnded = NewBcode(401, 12013, "the session has ended, please log in again")
	// ErrPasswordSignInNeedsDex is stopping password sign-in while users sign in with VelaUX's own passwords.
	ErrPasswordSignInNeedsDex = NewBcode(400, 12014, "password sign-in can only be switched off with SSO by dex as the login mode")
	// ErrPasswordSignInNoSSOAdmin is stopping password sign-in with no admin able to sign in through SSO.
	ErrPasswordSignInNoSSOAdmin = NewBcode(400, 12015, "no enabled admin has signed in through SSO yet, so no admin could sign in without a password; sign in as one through SSO first")
	// ErrPasswordSignInOff is a password sign-in, or a change needing one, while password sign-in is off.
	ErrPasswordSignInOff = NewBcode(400, 12016, "password sign-in is switched off; allow it again in Platform settings first")
	// ErrPasswordSessionEnded is a password session an admin ended when switching password sign-in off.
	ErrPasswordSessionEnded = NewBcode(401, 12017, "password sessions were ended; sign in again through SSO")
	// ErrLoginSetByInstall means the sign-in settings come from the install and change there
	ErrLoginSetByInstall = NewBcode(400, 12018, "how users sign in is set by the install; change it there")
)
