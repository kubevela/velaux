/*
Copyright 2022 The KubeVela Authors.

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
	// ErrSensitiveConfig means the config can not be read
	ErrSensitiveConfig = NewBcode(400, 16001, "the config is sensitive")

	// ErrNoConfigOrTarget means there is no target or config when creating the distribution.
	ErrNoConfigOrTarget = NewBcode(400, 16002, "you must specify the config name and destination to distribute")

	// ErrConfigExist means the config does exist
	ErrConfigExist = NewBcode(400, 16003, "the config name does exist")

	// ErrChangeTemplate the template of the config can not be changed
	ErrChangeTemplate = NewBcode(400, 16004, "the template of the config can not be changed")

	// ErrTemplateNotFound means the template does not exist
	ErrTemplateNotFound = NewBcode(404, 16005, "the template does not exist")

	// ErrConfigNotFound means the config does not exist
	ErrConfigNotFound = NewBcode(404, 16006, "the config does not exist")

	// ErrNotFoundDistribution means the distribution does not exist
	ErrNotFoundDistribution = NewBcode(404, 16007, "the distribution does not exist")

	// ErrChangeSecretType the secret type of the config can not be changed
	ErrChangeSecretType = NewBcode(400, 16008, "the secret type of the config can not be changed")
)

// ErrSensitiveConfigTemplate means a ConfigTemplate marked sensitive, whose
// Configs VelaUX cannot write yet: their properties belong in a Secret
// referenced by propertiesFrom, not inline in the Config.
var ErrSensitiveConfigTemplate = NewBcode(400, 16009, "configs of a sensitive ConfigTemplate cannot be written from VelaUX yet")

// ErrTemplateNamespaceNotAllowed means a config names a template outside the namespaces VelaUX
// offers templates from: the system namespace, and for a project config the project's.
var ErrTemplateNamespaceNotAllowed = NewBcode(400, 16010, "a config may use only a template from the system namespace or its project's namespace")

// ErrSecretsForbidden means the user may not list the Secrets of the namespace a config
// is made in, so its form takes a Secret's name typed in.
var ErrSecretsForbidden = NewBcode(403, 16011, "you may not list the Secrets where this config is made")

// ErrPropertiesSecretNotFound means a config names a Secret for its properties that is
// not in its namespace.
var ErrPropertiesSecretNotFound = NewBcode(404, 16012, "the Secret named for the config's properties is not in its namespace")

// ErrPropertiesSecretKey means the Secret named for a config's properties has no such key,
// or the key does not hold the properties as a JSON object.
var ErrPropertiesSecretKey = NewBcode(400, 16013, "the Secret's key must hold the config's properties as a JSON object")

// ErrPropertiesTwice means a config was given its properties inline and from a Secret.
var ErrPropertiesTwice = NewBcode(400, 16014, "a config takes its properties inline or from a Secret, not both")

// ErrPropertiesFromNeedsConfig means a config of a legacy template, kept as a Secret VelaUX
// writes, was asked to take its properties from another Secret.
var ErrPropertiesFromNeedsConfig = NewBcode(400, 16015, "only a config of a ConfigTemplate can take its properties from a Secret")

// ErrDistributionConfig means a distribution named a config outside its project's namespace.
var ErrDistributionConfig = NewBcode(400, 16016, "a distribution may send only its project's configs")

// ErrDistributionTarget means a distribution named a target that is not its project's.
var ErrDistributionTarget = NewBcode(400, 16017, "a distribution may go only to its project's targets")
