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

// ErrDefinitionNotFound definition is not exist
var ErrDefinitionNotFound = NewBcode(404, 70001, "definition does not exist")

// ErrDefinitionNoSchema definition not have schema
var ErrDefinitionNoSchema = NewBcode(400, 70002, "definition not have schema")

// ErrDefinitionTypeNotSupport definition type not support
var ErrDefinitionTypeNotSupport = NewBcode(400, 70003, "definition type not support")

// ErrInvalidDefinitionUISchema invalid custom definition ui schema
var ErrInvalidDefinitionUISchema = NewBcode(400, 70004, "invalid custom defnition ui schema")

// ErrDefinitionDocUnavailable no documentation could be generated for the definition
var ErrDefinitionDocUnavailable = NewBcode(400, 70005, "no documentation could be generated for this definition")

// ErrDefinitionScope the scope is neither project nor global
var ErrDefinitionScope = NewBcode(400, 70006, "a definition's scope is project or global")

// ErrDefinitionSpecInvalid is a definition spec to apply that is not a JSON object
var ErrDefinitionSpecInvalid = NewBcode(400, 70007, "a definition's spec to apply must be an object")

// ErrDefinitionRedirectRefused is a type KubeVela refuses to redirect: more
// than one definition replaces it, or one's replaces labels and annotation
// disagree. The message says which.
var ErrDefinitionRedirectRefused = NewBcode(409, 70008, "the type cannot be redirected to a definition replacing it")
