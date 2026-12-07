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

package service

import "context"

// BackgroundHeader marks a portal's call to a hub as its own doing, such as
// keeping a user's answers fresh, rather than the user's. A hub counts such
// calls apart from the user's, and only from the portal's key.
const BackgroundHeader = "X-VelaUX-Background"

type backgroundKey struct{}

// WithBackground marks ctx as a call made in the background.
func WithBackground(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

// InBackground is whether ctx is a call made in the background.
func InBackground(ctx context.Context) bool {
	b, _ := ctx.Value(backgroundKey{}).(bool)
	return b
}
