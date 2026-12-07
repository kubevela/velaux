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
package utils

import (
	"regexp"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/crate/naming"
)

// DefinitionType is a type as an Application writes it: a definition's name, or a
// crate's crate/line/name, either optionally pinned as @version.
type DefinitionType struct {
	Crate string
	Line  string
	Name  string
	// Object is the name of the definition object the type resolves to.
	Object  string
	Version string
}

// ParseDefinitionType reads typ, saying whether it is well formed. The version is
// not checked here.
func ParseDefinitionType(typ string) (DefinitionType, bool) {
	ref, version, _ := strings.Cut(typ, "@")
	parts := strings.Split(ref, "/")
	switch len(parts) {
	case 1:
		return DefinitionType{Name: ref, Object: ref, Version: version}, ref != ""
	case 3:
		crate, line, name := parts[0], parts[1], parts[2]
		if len(validation.IsDNS1123Label(crate)) > 0 || !naming.IsValidAPIVersion(line) || len(validation.IsDNS1123Subdomain(name)) > 0 {
			return DefinitionType{}, false
		}
		return DefinitionType{Crate: crate, Line: line, Name: name, Object: naming.DefinitionName(crate, line, name), Version: version}, true
	default:
		return DefinitionType{}, false
	}
}

// DefinitionTypeKey names typ's definition object, and its pin if any, with no
// slash, so it can stand in a URL path segment or a permission resource. A type
// that does not parse is its own key.
func DefinitionTypeKey(typ string) string {
	t, ok := ParseDefinitionType(typ)
	if !ok {
		return typ
	}
	if t.Version != "" {
		return t.Object + "@" + t.Version
	}
	return t.Object
}

// TypeOfDefinition is how an Application names def: crate/line/name for a
// crate's, which KubeVela refuses by the object's own name, and the object's name
// for any other. A crate's definition is known by spec.crate and spec.apiVersion,
// or the labels the crate render service stamps; its short name comes from the
// full-name annotation, since the name label is cut to 63 characters, then the
// label, then the object name after its crate-line- prefix.
func TypeOfDefinition(def *unstructured.Unstructured) string {
	name, labels := def.GetName(), def.GetLabels()
	crate, _, _ := unstructured.NestedString(def.Object, "spec", "crate")
	line, _, _ := unstructured.NestedString(def.Object, "spec", "apiVersion")
	if crate == "" || line == "" {
		crate, line = labels[types.LabelDefinitionCrate], labels[types.LabelDefinitionCrateAPIVersion]
	}
	if crate == "" || line == "" {
		return name
	}
	prefix := crate + "-" + line + "-"
	short := ""
	if full := def.GetAnnotations()[types.AnnoDefinitionCrateFullName]; strings.HasPrefix(full, prefix) {
		short = strings.TrimPrefix(full, prefix)
	} else if l := labels[types.LabelDefinitionName]; l != "" {
		short = l
	} else if strings.HasPrefix(name, prefix) {
		short = strings.TrimPrefix(name, prefix)
	}
	if short == "" {
		return name
	}
	return crate + "/" + line + "/" + short
}

// crateLine is a crate's API line: v<N>, v<N>beta<M> or v<N>alpha<M>.
var crateLine = regexp.MustCompile(`^v(\d+)(?:(alpha|beta)(\d+))?$`)

// lineRank orders a line as KEP-2.20 ranks them: stability class first (stable,
// then beta, then alpha), then N, then M, higher ranking first.
func lineRank(line string) (class, major, minor int) {
	m := crateLine.FindStringSubmatch(line)
	if m == nil {
		return 0, 0, 0
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[3])
	switch m[2] {
	case "":
		class = 3
	case "beta":
		class = 2
	default:
		class = 1
	}
	return class, major, minor
}

// IsStableLine reports whether a crate line is a stable one, v<N>.
func IsStableLine(line string) bool {
	class, _, _ := lineRank(line)
	return class == 3
}

// definitionGroup is what a type is ordered by: crate/name for a crate's, so its
// lines sit together, and the type itself for any other.
func definitionGroup(typ string) (group, line string) {
	t, ok := ParseDefinitionType(typ)
	if !ok || t.Crate == "" {
		return typ, ""
	}
	return t.Crate + "/" + t.Name, t.Line
}

// DefinitionTypeLess orders types for a list: by name, a crate's by crate and
// name, with the lines of one crate definition highest ranking first.
func DefinitionTypeLess(a, b string) bool {
	ga, la := definitionGroup(a)
	gb, lb := definitionGroup(b)
	if ga != gb {
		return ga < gb
	}
	ca, ma, na := lineRank(la)
	cb, mb, nb := lineRank(lb)
	if ca != cb {
		return ca > cb
	}
	if ma != mb {
		return ma > mb
	}
	return na > nb
}
