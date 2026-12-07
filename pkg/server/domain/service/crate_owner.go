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
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/oam"
	"github.com/oam-dev/kubevela/pkg/utils/addon"
)

// crateAppPrefix starts the name of the Application KubeVela keeps a crate's
// definitions in: crate-<crate>, in vela-system.
const crateAppPrefix = "crate-"

// crateAddons maps each crate Application to the addon whose Application
// installed it, read from the app.oam.dev labels KubeVela stamps on what an
// Application applies. A crate installed any other way has no entry.
func crateAddons(ctx context.Context, cli client.Client) map[string]string {
	apps := &v1beta1.ApplicationList{}
	if err := cli.List(ctx, apps, client.InNamespace(types.DefaultKubeVelaNS)); err != nil {
		klog.Warningf("read the crate Applications: %v", err)
		return nil
	}
	out := map[string]string{}
	for _, app := range apps.Items {
		installer := app.Labels[oam.LabelAppName]
		if strings.HasPrefix(app.Name, crateAppPrefix) && strings.HasPrefix(installer, addon.AddonAppPrefix) &&
			app.Labels[oam.LabelAppNamespace] == types.DefaultKubeVelaNS {
			out[app.Name] = addon.AppName2Addon(installer)
		}
	}
	return out
}

// ownerAddons answers which addon a definition came from: the addon whose
// Application owns it by reference, or the one that installed the crate
// Application its app.oam.dev labels name, as KubeVela marks a crate's
// definitions. The crate Applications are read once, on the first crate.
type ownerAddons struct {
	ctx    context.Context
	cli    client.Client
	crates map[string]string
	read   bool
}

func newOwnerAddons(ctx context.Context, cli client.Client) *ownerAddons {
	return &ownerAddons{ctx: ctx, cli: cli}
}

func (o *ownerAddons) of(def unstructured.Unstructured) string {
	for _, ref := range def.GetOwnerReferences() {
		if strings.HasPrefix(ref.Name, addon.AddonAppPrefix) {
			return addon.AppName2Addon(ref.Name)
		}
	}
	crateApp := def.GetLabels()[oam.LabelAppName]
	if !strings.HasPrefix(crateApp, crateAppPrefix) || def.GetLabels()[oam.LabelAppNamespace] != types.DefaultKubeVelaNS {
		return ""
	}
	if !o.read {
		o.crates, o.read = crateAddons(o.ctx, o.cli), true
	}
	return o.crates[crateApp]
}
