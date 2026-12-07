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
	"slices"
	"time"

	"k8s.io/klog/v2"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// hubRereadEvery is how often at most a hub's trust is read again after it
// refuses someone for their groups.
const hubRereadEvery = 10 * time.Second

// shutOut is whether someone in groups is in none of required. A hub whose
// list is not known, and someone not held to groups, are never shut out: the
// hub decides.
func shutOut(required, groups []string, held bool) bool {
	if !held || len(required) == 0 {
		return false
	}
	for _, g := range groups {
		if slices.Contains(required, g) {
			return false
		}
	}
	return true
}

func (h *hubServiceImpl) MarkClosed(ctx context.Context, user string, hubs []apisv1.HubBase) error {
	groups, held, err := h.Identity.GroupsOf(ctx, user)
	if err != nil {
		return err
	}
	for i := range hubs {
		hubs[i].Closed = shutOut(hubs[i].RequiredGroups, groups, held)
	}
	return nil
}

func (h *hubServiceImpl) ClosedTo(ctx context.Context, name, user string) error {
	h.healthMu.Lock()
	required := h.requiredGroups[name]
	h.healthMu.Unlock()
	if len(required) == 0 {
		return nil
	}
	groups, held, err := h.Identity.GroupsOf(ctx, user)
	if err != nil || !shutOut(required, groups, held) {
		return err
	}
	shown := name
	if hub, err := h.get(ctx, name); err == nil && hub.Alias != "" {
		shown = hub.Alias
	}
	// The groups are logged here, never told to the caller: an outsider would learn which group to get into.
	klog.Infof("hub %q closed to %q: in none of its required groups %v", name, user, required)
	return bcode.ErrIdentityGroups.SetMessage(shown + " takes only members of certain groups, and you are in none of them")
}

func (h *hubServiceImpl) HubRefusedGroups(name string) {
	h.healthMu.Lock()
	if time.Since(h.rereadAt[name]) < hubRereadEvery {
		h.healthMu.Unlock()
		return
	}
	if h.rereadAt == nil {
		h.rereadAt = map[string]time.Time{}
	}
	h.rereadAt[name] = time.Now()
	h.healthMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		want, err := h.TrustForHubs(ctx)
		if err == nil {
			err = h.checkTrust(ctx, name, want)
		}
		if err != nil {
			klog.Warningf("reading what hub %s trusts after it refused someone for their groups: %s", name, err.Error())
		}
	}()
}
