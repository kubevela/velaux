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

import (
	"testing"

	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/stretchr/testify/assert"
)

func TestHiddenAddonsAreLeftOutOfTheList(t *testing.T) {
	cases := map[string]struct {
		visible []string
		addons  []*pkgaddon.UIData
	}{
		"none hidden":                  {[]string{"a", "b"}, uiAddons("a", "b")},
		"one hidden":                   {[]string{"a", "c"}, uiAddons("a", "-b", "c")},
		"two hidden side by side":      {[]string{"a", "d"}, uiAddons("a", "-b", "-c", "d")},
		"two hidden, one of them last": {[]string{"a", "c"}, uiAddons("a", "-b", "c", "-d")},
		"all hidden":                   {[]string{}, uiAddons("-a", "-b", "-c")},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			names := []string{}
			assert.NotPanics(t, func() {
				for _, a := range visibleAddons(tc.addons) {
					names = append(names, a.Name)
				}
			})
			assert.Equal(t, tc.visible, names)
		})
	}
}

// uiAddons builds an addon per name; a leading "-" marks it hidden.
func uiAddons(names ...string) []*pkgaddon.UIData {
	var addons []*pkgaddon.UIData
	for _, n := range names {
		hidden := n[0] == '-'
		if hidden {
			n = n[1:]
		}
		addons = append(addons, &pkgaddon.UIData{Meta: pkgaddon.Meta{Name: n, Invisible: hidden}})
	}
	return addons
}
