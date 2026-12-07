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
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"

	"github.com/oam-dev/kubevela/apis/types"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// Stamped on a definition a portal release applied: the release, and a digest
// of the spec it left, so a later release can tell a hand edit since.
const (
	DefinitionReleaseAnnotation       = "velaux.oam.dev/release"
	DefinitionReleaseDigestAnnotation = "velaux.oam.dev/release-digest"
)

// ApplyDefinition makes a global definition's spec req.Spec, as a whole,
// creating the definition where there is none. Its labels and annotations
// are the hub's own and stay. On a dry run it only says what it would do.
// For a release, it says how the definition had drifted from what releases
// put there, and stamps what it applies.
func (d *definitionServiceImpl) ApplyDefinition(ctx context.Context, name string, req apisv1.ApplyDefinitionRequest, dryRun bool) (*apisv1.ApplyDefinitionResponse, error) {
	apiVersion, kind, err := getKindAndVersion(req.Type)
	if err != nil {
		return nil, err
	}
	var spec map[string]interface{}
	if json.Unmarshal(req.Spec, &spec) != nil || spec == nil {
		return nil, bcode.ErrDefinitionSpecInvalid
	}
	def := &unstructured.Unstructured{}
	def.SetAPIVersion(apiVersion)
	def.SetKind(kind)
	err = d.KubeClient.Get(ctx, k8stypes.NamespacedName{Namespace: types.DefaultKubeVelaNS, Name: name}, def)
	switch {
	case apierrors.IsNotFound(err):
		if dryRun {
			return &apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionCreated}, nil
		}
		def.SetName(name)
		def.SetNamespace(types.DefaultKubeVelaNS)
		def.Object["spec"] = spec
		if err := d.KubeClient.Create(ctx, def); err != nil {
			return nil, err
		}
		klog.Infof("definition %s %s created", req.Type, name)
		if err := d.stamp(ctx, def, req.Release); err != nil {
			return nil, err
		}
		return &apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionCreated}, nil
	case err != nil:
		return nil, err
	}
	res := &apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionUnchanged}
	res.Differs = differingPaths(pruneZero(def.Object["spec"]), pruneZero(spec), "")
	anns := def.GetAnnotations()
	res.HeldRelease = anns[DefinitionReleaseAnnotation]
	if req.Release != "" && len(res.Differs) > 0 {
		switch {
		case res.HeldRelease == "":
			res.Drift = apisv1.DefinitionDriftUnreleased
		case anns[DefinitionReleaseDigestAnnotation] != specDigest(def.Object["spec"]):
			res.Drift = apisv1.DefinitionDriftChanged
		}
	}
	if len(res.Differs) > 0 {
		res.Result = apisv1.DefinitionChanged
	}
	if dryRun {
		return res, nil
	}
	if len(res.Differs) > 0 {
		def.Object["spec"] = spec
		if err := d.KubeClient.Update(ctx, def); err != nil {
			return nil, err
		}
		klog.Infof("definition %s %s changed at %v", req.Type, name, res.Differs)
	}
	if err := d.stamp(ctx, def, req.Release); err != nil {
		return nil, err
	}
	return res, nil
}

// stamp marks def, as the hub holds it now, as release's, unless it is
// already marked so.
func (d *definitionServiceImpl) stamp(ctx context.Context, def *unstructured.Unstructured, release string) error {
	if release == "" {
		return nil
	}
	anns := def.GetAnnotations()
	digest := specDigest(def.Object["spec"])
	if anns[DefinitionReleaseAnnotation] == release && anns[DefinitionReleaseDigestAnnotation] == digest {
		return nil
	}
	if anns == nil {
		anns = map[string]string{}
	}
	anns[DefinitionReleaseAnnotation] = release
	anns[DefinitionReleaseDigestAnnotation] = digest
	def.SetAnnotations(anns)
	return d.KubeClient.Update(ctx, def)
}

// specDigest is a short digest of spec with its zero values left out.
func specDigest(spec interface{}) string {
	b, _ := json.Marshal(pruneZero(spec))
	sum := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(sum[:12])
}

// pruneZero is v with every zero value left out (empty strings, objects and
// lists, false, 0, null), as Go's API types write a field they do not hold.
func pruneZero(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for k, x := range t {
			if p := pruneZero(x); p != nil {
				out[k] = p
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []interface{}:
		if len(t) == 0 {
			return nil
		}
		out := make([]interface{}, len(t))
		for i, x := range t {
			out[i] = pruneZero(x)
		}
		return out
	case string:
		if t == "" {
			return nil
		}
	case bool:
		if !t {
			return nil
		}
	case float64:
		if t == 0 {
			return nil
		}
	case int64:
		if t == 0 {
			return nil
		}
	}
	return v
}
