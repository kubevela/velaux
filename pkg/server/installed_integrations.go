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

package server

import (
	"context"
	"fmt"
	"time"

	"github.com/oam-dev/kubevela/apis/types"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// installedIntegrationsKey is the ConfigMap key the install's token
// integrations are listed under, as the API writes them.
const installedIntegrationsKey = "integrations"

// readInstalledIntegrations is the token integrations the ConfigMap name in
// vela-system declares, and whether it is there.
func readInstalledIntegrations(ctx context.Context, cli client.Client, name string) ([]apisv1.TokenIntegration, bool, error) {
	cm := &corev1.ConfigMap{}
	if err := cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: name}, cm); err != nil {
		if kerrors.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	raw, ok := cm.Data[installedIntegrationsKey]
	if !ok {
		// Applying nothing would remove every installed integration; the
		// install writes [] for none.
		return nil, true, fmt.Errorf("%s/%s has no %s key", types.DefaultKubeVelaNS, name, installedIntegrationsKey)
	}
	var ins []apisv1.TokenIntegration
	if err := yaml.UnmarshalStrict([]byte(raw), &ins); err != nil {
		return nil, true, fmt.Errorf("%s/%s %s: %w", types.DefaultKubeVelaNS, name, installedIntegrationsKey, err)
	}
	return ins, true, nil
}

// keepInstalledIntegrations applies the install's token integrations at start
// and every few minutes after, so a changed ConfigMap needs no restart.
func (s *restServer) keepInstalledIntegrations(ctx context.Context) {
	name := s.cfg.TokenIntegrationsConfigMap
	for {
		ins, found, err := readInstalledIntegrations(ctx, s.ServerKubeClient, name)
		switch {
		case err != nil:
			klog.Warningf("reading the install's token integrations: %s", err.Error())
		case !found:
			klog.Warningf("the install's token integrations are in %s/%s, which is not there", types.DefaultKubeVelaNS, name)
		default:
			if err := s.TokenIntegrationService.ApplyInstalled(ctx, ins); err != nil {
				klog.Warningf("applying the install's token integrations: %s", err.Error())
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
	}
}
