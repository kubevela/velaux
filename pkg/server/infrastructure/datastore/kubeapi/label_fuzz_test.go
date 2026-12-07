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

package kubeapi

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/util/validation"
)

// fzLabelSame is what verifyValue does not tell apart: case, and "@" or " " for "-".
func fzLabelSame(v string) string {
	return strings.ToLower(strings.NewReplacer("@", "-", " ", "-").Replace(v))
}

// FuzzVerifyValue checks every index value becomes a valid label value, the
// same one each time and whatever its case, and that two values verifyValue
// is meant to tell apart never share one.
func FuzzVerifyValue(f *testing.F) {
	for _, s := range [][2]string{
		{"Kilgore@example.com", "kilgore-example.com"},
		{"kilgore+ops@example.com", "kilgore+dev@example.com"},
		{"a6caf4a3-4102-4aed-94ef-125a25bda659@9f03bc5a-4dee-4812-b161-07f1be437c7b.com", "a6caf4a3-4102-4aed-94ef-125a25bda659@9f03bc5a-4dee-4812-b161-07f1be437c7c.com"},
		{"-leading@example.com", "leading@example.com"},
		{"Eliot Rosewater's group/team", "Eliot Rosewater's group-team"},
		{strings.Repeat("a", 63), strings.Repeat("a", 64)},
		{"", "h-"},
		{"a_b", "a-b"},
		{"K", "k"},
		{"İ", "i̇"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if !utf8.ValidString(a) || !utf8.ValidString(b) {
			return
		}
		va, vb := verifyValue(a), verifyValue(b)
		require.Empty(t, validation.IsValidLabelValue(va), "%q became %q", a, va)
		require.Empty(t, validation.IsValidLabelValue(vb), "%q became %q", b, vb)
		assert.Equal(t, va, verifyValue(a))
		// Upper-casing some runes (dotless i, long s) is not undone by lower-casing.
		up := strings.ToUpper(a)
		if lowerUp, lowerA := strings.ToLower(up), strings.ToLower(a); lowerUp == lowerA {
			assert.Equal(t, va, verifyValue(up), "%q in upper case", a)
		}
		if fzLabelSame(a) != fzLabelSame(b) {
			assert.NotEqual(t, va, vb, "%q and %q share a label", a, b)
		}
	})
}

// TestVerifyValueHashIsNotAValue keeps a value spelled as another value's hash
// from sharing its label.
func TestVerifyValueHashIsNotAValue(t *testing.T) {
	long := strings.Repeat("kilgore.trout", 6) + "@example.com"
	hashed := verifyValue(long)
	require.True(t, strings.HasPrefix(hashed, "h-"))
	assert.NotEqual(t, hashed, verifyValue(hashed), "%q and %q share a label", long, hashed)
}
