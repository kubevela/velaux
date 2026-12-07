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
	"sync"
	"time"

	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/oam"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// kubeVelaVersionTTL is how long a read of the controller's version is reused,
// since system info is read on every page load.
const kubeVelaVersionTTL = time.Minute

var kubeVelaVersionCache struct {
	sync.Mutex
	reader  client.Reader
	version string
	readAt  time.Time
}

// cachedKubeVelaVersion is kubeVelaVersion, read through the same client at
// most once a minute.
func cachedKubeVelaVersion(ctx context.Context, reader client.Reader, namespace string) string {
	c := &kubeVelaVersionCache
	c.Lock()
	defer c.Unlock()
	if c.reader == reader && !c.readAt.IsZero() && time.Since(c.readAt) < kubeVelaVersionTTL {
		return c.version
	}
	c.reader, c.version, c.readAt = reader, kubeVelaVersion(ctx, reader, namespace), time.Now()
	return c.version
}

// kubeVelaVersion is the version of the KubeVela controller in namespace,
// without a leading v: its chart's app.kubernetes.io/version label, or else
// the image tag of its kubevela container, or of any container where none is
// named so. Empty when there is no controller there, or nothing says.
func kubeVelaVersion(ctx context.Context, reader client.Reader, namespace string) string {
	d, ok := controllerDeployment(ctx, reader, namespace)
	if !ok {
		return ""
	}
	if v := d.Labels["app.kubernetes.io/version"]; v != "" {
		return strings.TrimPrefix(v, "v")
	}
	containers := d.Spec.Template.Spec.Containers
	for _, c := range containers {
		if c.Name == types.DefaultKubeVelaReleaseName {
			return imageTag(c.Image)
		}
	}
	for _, c := range containers {
		if v := imageTag(c.Image); v != "" {
			return v
		}
	}
	return ""
}

// controllerDeployment is the KubeVela controller's Deployment in namespace, found by its
// controller label, or by name for charts from before the label.
func controllerDeployment(ctx context.Context, reader client.Reader, namespace string) (*appsv1.Deployment, bool) {
	deployments := &appsv1.DeploymentList{}
	if err := reader.List(ctx, deployments, client.InNamespace(namespace), client.MatchingLabels{oam.LabelControllerName: oam.ApplicationControllerName}); err != nil {
		klog.V(4).InfoS("Failed to read the KubeVela controller's version", "err", err)
		return nil, false
	}
	if len(deployments.Items) > 0 {
		return &deployments.Items[0], true
	}
	d := &appsv1.Deployment{}
	if err := reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: types.KubeVelaControllerDeployment}, d); err != nil {
		return nil, false
	}
	return d, true
}

// imageTag is an image reference's tag without a leading v, or empty for one
// pinned by digest alone.
func imageTag(image string) string {
	image, _, _ = strings.Cut(image, "@")
	slash := strings.LastIndex(image, "/")
	colon := strings.LastIndex(image, ":")
	if colon <= slash {
		return ""
	}
	return strings.TrimPrefix(image[colon+1:], "v")
}
