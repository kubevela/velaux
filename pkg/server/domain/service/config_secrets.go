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
	"encoding/json"
	"sort"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	configv1alpha1 "github.com/oam-dev/kubevela/apis/config.oam.dev/v1alpha1"
	"github.com/oam-dev/kubevela/apis/types"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// notConfigSources are the Secret types no config reads its properties from.
var notConfigSources = map[corev1.SecretType]bool{
	"helm.sh/release.v1":                 true,
	corev1.SecretTypeServiceAccountToken: true,
}

// ListSecrets lists the Secrets a config's properties may come from: those in the
// namespace the config is made in, the project's or the system's, with the keys
// holding a JSON object, as the Config webhook reads them. It reads as the signed-in
// user, through the impersonating client, so Kubernetes decides which they see.
func (u *configServiceImpl) ListSecrets(ctx context.Context, project string) ([]*apis.SecretSummary, error) {
	ns := GlobalConfigNamespace
	if !isGlobal(project) {
		pro, err := u.ProjectService.GetProject(ctx, project)
		if err != nil {
			return nil, err
		}
		ns = pro.GetNamespace()
	}
	var list corev1.SecretList
	if err := u.KubeClient.List(ctx, &list, client.InNamespace(ns)); err != nil {
		if apierrors.IsForbidden(err) {
			return nil, bcode.ErrSecretsForbidden
		}
		return nil, err
	}
	secrets := []*apis.SecretSummary{}
	for _, s := range list.Items {
		if notConfigSources[s.Type] || s.Labels[types.LabelConfigCatalog] != "" {
			continue
		}
		keys := make([]string, 0, len(s.Data))
		for k, v := range s.Data {
			if holdsObject(v) {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			continue
		}
		sort.Strings(keys)
		secrets = append(secrets, &apis.SecretSummary{Name: s.Name, Type: string(s.Type), Keys: keys})
	}
	sort.Slice(secrets, func(i, j int) bool { return secrets[i].Name < secrets[j].Name })
	return secrets, nil
}

// holdsObject is whether a Secret value is a JSON object, the only shape a config's
// properties take.
func holdsObject(v []byte) bool {
	var obj map[string]interface{}
	return json.Unmarshal(v, &obj) == nil
}

// defaultPropertiesKey is the key a config reads its properties from when its
// propertiesFrom names none, as the Config webhook reads it.
const defaultPropertiesKey = "properties"

// propertiesFromSecret reads the properties a config would take from a Secret in
// its namespace. It reads as the signed-in user, so a config can name only a
// Secret its writer may read; the properties are checked, never returned.
func (u *configServiceImpl) propertiesFromSecret(ctx context.Context, ns string, from *apis.PropertiesFrom) (map[string]interface{}, error) {
	key := from.SecretRef.Key
	if key == "" {
		key = defaultPropertiesKey
	}
	var s corev1.Secret
	if err := u.KubeClient.Get(ctx, client.ObjectKey{Namespace: ns, Name: from.SecretRef.Name}, &s); err != nil {
		switch {
		case apierrors.IsForbidden(err):
			return nil, bcode.ErrSecretsForbidden
		case apierrors.IsNotFound(err):
			return nil, bcode.ErrPropertiesSecretNotFound
		}
		return nil, err
	}
	raw, ok := s.Data[key]
	if !ok {
		return nil, bcode.ErrPropertiesSecretKey
	}
	properties := map[string]interface{}{}
	if err := json.Unmarshal(raw, &properties); err != nil {
		return nil, bcode.ErrPropertiesSecretKey
	}
	return properties, nil
}

// configProperties reads a request's properties, inline or from a Secret.
func (u *configServiceImpl) configProperties(ctx context.Context, ns, inline string, from *apis.PropertiesFrom) (map[string]interface{}, error) {
	if from != nil {
		if inline != "" {
			return nil, bcode.ErrPropertiesTwice
		}
		return u.propertiesFromSecret(ctx, ns, from)
	}
	properties := map[string]interface{}{}
	if err := json.Unmarshal([]byte(inline), &properties); err != nil {
		return nil, err
	}
	return properties, nil
}

func propertiesReference(from *apis.PropertiesFrom) *configv1alpha1.PropertiesReference {
	if from == nil {
		return nil
	}
	return &configv1alpha1.PropertiesReference{SecretRef: configv1alpha1.SecretKeySelector{Name: from.SecretRef.Name, Key: from.SecretRef.Key}}
}
