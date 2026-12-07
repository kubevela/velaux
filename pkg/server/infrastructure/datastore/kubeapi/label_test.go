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

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/util/validation"
)

func TestAnIndexValueIsAlwaysAValidLabel(t *testing.T) {
	assert.Equal(t, "kilgore-example.com", verifyValue("Kilgore@example.com"), "a value that fits is kept readable, as stored before")
	for _, v := range []string{
		"a6caf4a3-4102-4aed-94ef-125a25bda659@9f03bc5a-4dee-4812-b161-07f1be437c7b.com",
		"kilgore+ops@example.com",
		"-leading@example.com",
		"Eliot Rosewater's group/team",
	} {
		got := verifyValue(v)
		assert.Empty(t, validation.IsValidLabelValue(got), "%q became %q", v, got)
		assert.Equal(t, got, verifyValue(v), "the same each time, so a lookup finds what was written")
		assert.Equal(t, got, verifyValue(strings.ToUpper(v)), "case does not matter, as before")
	}
	assert.NotEqual(t, verifyValue("kilgore+ops@example.com"), verifyValue("kilgore+dev@example.com"))
}
