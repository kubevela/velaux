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

	"github.com/kubevela/velaux/pkg/server/domain/model"
)

// A portal ceiling bounds what a user's platform roles allow on a call made
// on the Global Portal's word alone; their project roles are taken whole.
const (
	// PortalCeilingView lets platform roles only list and view resources in portalViewable.
	PortalCeilingView = "view"
	// PortalCeilingProject lets platform roles allow nothing.
	PortalCeilingProject = "project"
)

type portalCeilingKey struct{}

// WithPortalCeiling is ctx for a call held to ceiling.
func WithPortalCeiling(ctx context.Context, ceiling string) context.Context {
	return context.WithValue(ctx, portalCeilingKey{}, ceiling)
}

// PortalCeilingFrom is the ceiling ctx's call is held to, or "" for none.
func PortalCeilingFrom(ctx context.Context) string {
	c, _ := ctx.Value(portalCeilingKey{}).(string)
	return c
}

type jobTokenKey struct{}

// WithJobToken is ctx for a call a CI job makes through the portal, with
// the job's own token.
func WithJobToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, jobTokenKey{}, token)
}

// JobTokenFrom is the CI job token ctx's call carries, or "".
func JobTokenFrom(ctx context.Context) string {
	t, _ := ctx.Value(jobTokenKey{}).(string)
	return t
}

// portalViewable is the resources a platform role may view on the portal's
// word at PortalRolesView: none of them hold secrets.
var portalViewable = map[string]bool{resourceDefinition: true, "cluster": true, "namespace": true, "target": true, resourceAddon: true, "addonRegistry": true, "project": true}

// viewOnly is whether perm only lists or views resources in portalViewable.
func viewOnly(perm *model.Permission) bool {
	if len(perm.Resources) == 0 || !viewActions(perm.Actions) {
		return false
	}
	for _, r := range perm.Resources {
		if !viewable(r) {
			return false
		}
	}
	return true
}

// viewActions is whether actions only list or view.
func viewActions(actions []string) bool {
	if len(actions) == 0 {
		return false
	}
	for _, a := range actions {
		if a != actionList && a != actionDetail {
			return false
		}
	}
	return true
}

// viewable is whether every part of resource is in portalViewable.
func viewable(resource string) bool {
	segs := strings.Split(resource, "/")
	for i, seg := range segs {
		kind, _, _ := strings.Cut(seg, ":")
		// A cluster's own parts may be named as a whole; anything else's may hold secrets.
		if kind == "*" && i > 0 && strings.HasPrefix(segs[i-1], "cluster:") {
			continue
		}
		if !portalViewable[kind] {
			return false
		}
	}
	return true
}

// withinCeiling is whether platform roles may allow ra on a call held to ceiling.
func withinCeiling(ceiling string, ra *RequestResourceAction) bool {
	switch ceiling {
	case "":
		return true
	case PortalCeilingView:
		return viewActions(ra.actions) && viewable(ra.resource.String())
	}
	return false
}
