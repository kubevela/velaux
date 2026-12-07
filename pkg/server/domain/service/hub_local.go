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
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// annotationJoinTokenExpires is when the join token in a local hub's Secret
// stops working.
const annotationJoinTokenExpires = "velaux.oam.dev/join-token-expires"

// localTokenRenewBefore is how long before it expires a local hub's join
// token is replaced.
const localTokenRenewBefore = 15 * time.Minute

var localHubNow = time.Now

// LocalHub is a hub on the portal's own cluster, joined with a token the
// portal writes to a Secret the hub mounts.
type LocalHub struct {
	Hubs HubService
	// Client writes the Secret, as the portal's own ServiceAccount.
	Client    client.Client
	Namespace string
	Secret    string
	// Hub is the name the local hub joins as, and URL the address it gives;
	// its token joins no other.
	Hub string
	URL string
}

// Keep writes a join token to the Secret while the hub has not joined,
// replacing it before it expires, and empties it once the hub has joined.
// It reports whether the hub has joined.
func (l LocalHub) Keep(ctx context.Context) (bool, error) {
	key := client.ObjectKey{Namespace: l.Namespace, Name: l.Secret}
	_, err := l.Hubs.GetHub(ctx, l.Hub)
	switch {
	case err == nil:
		// The Secret stays, emptied, so a restarted hub still mounts it.
		sec := &corev1.Secret{}
		if err := l.Client.Get(ctx, key, sec); err != nil {
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			return true, fmt.Errorf("read the local hub's join token %s: %w", key, err)
		}
		if len(sec.Data["token"]) == 0 {
			return true, nil
		}
		sec.Data = map[string][]byte{"token": nil}
		delete(sec.Annotations, annotationJoinTokenExpires)
		if err := l.Client.Update(ctx, sec); err != nil {
			return true, fmt.Errorf("clear the local hub's join token %s: %w", key, err)
		}
		return true, nil
	case !errors.Is(err, bcode.ErrHubNotFound):
		return false, err
	}
	sec := &corev1.Secret{}
	err = l.Client.Get(ctx, key, sec)
	exists := err == nil
	if err != nil && !apierrors.IsNotFound(err) {
		return false, fmt.Errorf("read the local hub's join token %s: %w", key, err)
	}
	if exists {
		if expires, perr := time.Parse(time.RFC3339, sec.Annotations[annotationJoinTokenExpires]); perr == nil && localHubNow().Add(localTokenRenewBefore).Before(expires) {
			// A token used by a join the portal has since removed is still
			// within its time, but joins nothing.
			unused, uerr := l.Hubs.JoinTokenUnused(ctx, string(sec.Data["token"]))
			if uerr != nil {
				return false, uerr
			}
			if unused {
				return false, nil
			}
		}
	}
	token, err := l.Hubs.CreateJoinTokenFor(ctx, "local-hub", l.Hub, l.URL)
	if err != nil {
		return false, err
	}
	replaced := string(sec.Data["token"])
	sec.Namespace, sec.Name = l.Namespace, l.Secret
	if sec.Annotations == nil {
		sec.Annotations = map[string]string{}
	}
	sec.Annotations[annotationJoinTokenExpires] = token.ExpiresAt.UTC().Format(time.RFC3339)
	sec.Data = map[string][]byte{"token": []byte(token.Token)}
	if exists {
		err = l.Client.Update(ctx, sec)
	} else {
		err = l.Client.Create(ctx, sec)
	}
	if err != nil {
		// Another replica wrote first; the token made here is nobody's.
		if rerr := l.Hubs.RevokeJoinToken(ctx, token.Token); rerr != nil {
			err = errors.Join(err, rerr)
		}
		return false, fmt.Errorf("write the local hub's join token %s: %w", key, err)
	}
	if replaced != "" {
		if err := l.Hubs.RevokeJoinToken(ctx, replaced); err != nil {
			return false, fmt.Errorf("revoke the local hub's earlier join token: %w", err)
		}
	}
	return false, nil
}
