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

// ErrRateLimited means a caller made too many requests in too short a time.
var ErrRateLimited = NewBcode(429, 29001, "too many requests; wait a moment and try again")

// ErrCallLimitInvalid means a call limit is not one VelaUX can keep to.
var ErrCallLimitInvalid = NewBcode(400, 29002, "a call limit is 0 or more calls a second, and, above 0, a burst of 1 or more")
