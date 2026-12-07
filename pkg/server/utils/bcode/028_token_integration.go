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
	// ErrTokenIntegrationInvalid is a token integration that cannot be used
	ErrTokenIntegrationInvalid = NewBcode(400, 28001, "a token integration needs a name, a type (okta, github, kubernetes or oidc), an https issuer (plain http only on this machine), an audience, and any CA bundle as PEM")
	// ErrTokenRuleClaims is a token rule with no claim, or a claim it cannot match
	ErrTokenRuleClaims = NewBcode(400, 28002, "each token rule names at least one claim to match, each with a value and equals, prefix or glob")
	// ErrTokenRuleGlob is a glob in a token rule where globs are switched off
	ErrTokenRuleGlob = NewBcode(400, 28003, "glob patterns in token rules are switched off here; match by equals or prefix, or switch globs on")
	// ErrTokenUntrusted is a token no enabled integration trusts
	ErrTokenUntrusted = NewBcode(401, 28004, "the token is not one this VelaUX trusts; check its issuer, audience and expiry against a token integration")
	// ErrTokenNoRule is a trusted token no rule matches
	ErrTokenNoRule = NewBcode(403, 28005, "the token is trusted, but no rule on its token integration matches it")
	// ErrTokenAccount is a token rule whose service account is not the one it was written for
	ErrTokenAccount = NewBcode(403, 28006, "the token rule's service account is gone or was made again since the rule; save the rule again to point it at the account as it is now")
	// ErrTokenIntegrationNotFound is a token integration that does not exist
	ErrTokenIntegrationNotFound = NewBcode(404, 28007, "the token integration does not exist")
)
