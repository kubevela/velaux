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
	// ErrHubNotFound is a hub the portal does not serve
	ErrHubNotFound = NewBcode(404, 27001, "the hub does not exist")
	// ErrHubExists is a hub added under a name already taken
	ErrHubExists = NewBcode(400, 27002, "a hub with this name already exists")
	// ErrHubKeyInvalid is a hub added with something that is not a service key
	ErrHubKeyInvalid = NewBcode(400, 27003, "the hub's key must be a service key from that hub (vsk_...)")
	// ErrHubURLInvalid is a hub address that is not an https origin, or http on this machine
	ErrHubURLInvalid = NewBcode(400, 27004, "the hub's URL must be an https address with no path (http only for localhost)")
	// ErrHubUnreachable is a hub the portal cannot reach
	ErrHubUnreachable = NewBcode(502, 27005, "the hub cannot be reached")
)

// ErrAllHubsListUnknown is a list, or a value for it, All Hubs does not read.
var ErrAllHubsListUnknown = NewBcode(400, 27006, "All Hubs does not list that")

// ErrHubLabelInvalid is a hub label, or a key to group hubs by, outside Kubernetes label syntax.
var ErrHubLabelInvalid = NewBcode(400, 27007, "hub labels follow Kubernetes label syntax: a key like env or example.com/team, and a value of letters, digits, '-', '_' and '.'")

// ErrJoinTokenInvalid is a join token that is unknown, wrong, ended or used
var ErrJoinTokenInvalid = NewBcode(401, 27008, "the join token is invalid, has ended, or has been used; ask the portal's admin for a new one")

// ErrAllHubsPage means a page across hubs was asked for wrongly.
var ErrAllHubsPage = NewBcode(400, 27009, "a page of All Hubs takes a limit of 1 or more, and a cursor from the page before; start again from the first page")

// ErrAllHubsVersionNotFound means no hub answering holds that version of that name.
var ErrAllHubsVersionNotFound = NewBcode(404, 27010, "no hub holds that version")

// ErrReleaseNotFound is a release the portal does not have.
var ErrReleaseNotFound = NewBcode(404, 27011, "no such release")

// ErrReleaseNotReady is a deploy, promote or stop a release is not at.
var ErrReleaseNotReady = NewBcode(400, 27012, "the release is not ready for that: deploy comes once, after staging; promote follows a deploy; a done or stopped release goes no further")

// ErrReleaseInvalid is a release that is neither a definition with a name and a spec, nor an addon or crate version.
var ErrReleaseInvalid = NewBcode(400, 27013, "a release is either a whole definition (a ComponentDefinition, TraitDefinition, PolicyDefinition or WorkflowStepDefinition with a name and a spec) or an addon or crate with a name, a version and a registry")

// ErrReleasePathInvalid is a release path with an unnamed, repeated or label-less step.
var ErrReleasePathInvalid = NewBcode(400, 27014, "each step on a release path needs its own name and at least one hub label, key=value")

// ErrReleaseConflicts is a deploy or promote with conflicts on its step not yet acknowledged.
var ErrReleaseConflicts = NewBcode(409, 27015, "the release has conflicts on this step; acknowledge each one before going on")

// ErrReleasePathMissing is a release staged on a portal with no release path.
var ErrReleasePathMissing = NewBcode(400, 27016, "set the portal's release path before staging a release")

// ErrReleaseConflictNotFound is a conflict the release does not have.
var ErrReleaseConflictNotFound = NewBcode(404, 27017, "the release has no such conflict")

// ErrArtifactRegistryNotFound is a registry the portal does not have.
var ErrArtifactRegistryNotFound = NewBcode(404, 27018, "no such registry")

// ErrArtifactRegistryExists is a registry added under a name already taken.
var ErrArtifactRegistryExists = NewBcode(400, 27019, "a registry with this name already exists")

// ErrArtifactRegistryInvalid is a registry that is not an oci:// address, or one over plain http off this machine.
var ErrArtifactRegistryInvalid = NewBcode(400, 27020, "a registry is a lower-case name and an oci:// address (host, optional path, no query); plain http only for localhost")

// ErrInstallInvalid is an install that is not an addon or crate with a name, a version and a registry.
var ErrInstallInvalid = NewBcode(400, 27021, "a release install is an addon or a crate, with a name, a version and a registry")

// ErrInstallUnsupported is an install on a hub with no component definition of that kind.
var ErrInstallUnsupported = NewBcode(400, 27022, "this hub has no component definition of that kind; installing addons and crates as components needs KubeVela v1.12.0-alpha.3 or later with EnableAddonComponent or EnableCrateComponent")

// ErrInstallRegistryMissing is an install naming a registry the hub does not have.
var ErrInstallRegistryMissing = NewBcode(400, 27023, "this hub has no registry of that name for that kind")

// ErrInstallVersionUnavailable is an install of a version the hub's registry does not serve.
var ErrInstallVersionUnavailable = NewBcode(400, 27034, "this hub's registry does not serve that version")

// ErrArtifactRegistryInUse is a registry removed while a release watch reads it.
var ErrArtifactRegistryInUse = NewBcode(400, 27024, "a release watch reads this registry; remove the watch first")

// ErrReleaseWatchNotFound is a release watch the portal does not have.
var ErrReleaseWatchNotFound = NewBcode(404, 27025, "no such release watch")

// ErrReleaseWatchExists is a release watch added under a name already taken.
var ErrReleaseWatchExists = NewBcode(400, 27026, "a release watch with this name already exists")

// ErrReleaseWatchInvalid is a release watch missing what it needs, or with a range that is not semver.
var ErrReleaseWatchInvalid = NewBcode(400, 27027, "a release watch needs a lower-case name, an addon or crate kind, an artifact, the hubs' registry name, a repository path with no '..', a semver range if any, and an interval of a minute or more")

// ErrReleaseWatchRunAs is a release watch set to run as someone who is not a service account.
var ErrReleaseWatchRunAs = NewBcode(400, 27028, "a release watch runs as a service account on the portal")

// ErrReleaseWatchVersionNotFound is a version staged by hand that the watched repository does not hold.
var ErrReleaseWatchVersionNotFound = NewBcode(404, 27029, "the watched repository holds no such version")

// ErrExperimentalFeatureUnknown is an experimental feature this VelaUX does not have.
var ErrExperimentalFeatureUnknown = NewBcode(400, 27030, "no such experimental feature")

// ErrReleasesOff is a call to releases while that experimental feature is off.
var ErrReleasesOff = NewBcode(404, 27031, "Rollouts is an experimental feature that is switched off; an admin can switch it on in Platform settings")

// ErrExperimentalFeatureNotEnabled is switching on an experimental feature whose
// feature gate this VelaUX was not started with.
var ErrExperimentalFeatureNotEnabled = NewBcode(400, 27032, "this experimental feature is not enabled here; VelaUX must be started with its feature gate")

// ErrRolloutsNotEnabled is a call to Rollouts on a VelaUX started without its feature gate.
var ErrRolloutsNotEnabled = NewBcode(404, 27033, "Rollouts is an experimental feature that is not enabled; start VelaUX with --feature-gates=EnableRollouts=true")
