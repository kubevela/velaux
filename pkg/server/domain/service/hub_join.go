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
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// JoinTokenPrefix starts every join token, so a leaked one is easy to find.
const JoinTokenPrefix = "vjt_"

// joinTokenLifetime is how long a join token lasts.
const joinTokenLifetime = time.Hour

// joinTimeout bounds a hub's call to join its portal.
const joinTimeout = 30 * time.Second

func (h *hubServiceImpl) CreateJoinToken(ctx context.Context, creator string) (*apisv1.CreateJoinTokenResponse, error) {
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	secret, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	token := &model.JoinToken{ID: id, Hash: hashSecret(secret), Creator: creator, ExpiresAt: time.Now().Add(joinTokenLifetime), HubLabels: HubLabelsOf(ctx)}
	if err := h.Store.Add(ctx, token); err != nil {
		return nil, err
	}
	klog.Infof("join token %s made by %s", id, creator)
	return &apisv1.CreateJoinTokenResponse{Token: JoinTokenPrefix + id + "_" + secret, ExpiresAt: token.ExpiresAt}, nil
}

// JoinHub adds the hub a join token is presented for, as CreateHub would,
// once the portal has reached it with the key it brings, and uses the token up. It answers with what the hub should trust.
func (h *hubServiceImpl) JoinHub(ctx context.Context, req apisv1.JoinHubRequest) (*apisv1.PortalTrust, error) {
	id, secret, ok := strings.Cut(strings.TrimPrefix(req.Token, JoinTokenPrefix), "_")
	if !strings.HasPrefix(req.Token, JoinTokenPrefix) || !ok || id == "" || secret == "" {
		return nil, bcode.ErrJoinTokenInvalid
	}
	token := &model.JoinToken{ID: id}
	if err := h.Store.Get(ctx, token); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrJoinTokenInvalid
		}
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(hashSecret(secret)), []byte(token.Hash)) != 1 || time.Now().After(token.ExpiresAt) {
		return nil, bcode.ErrJoinTokenInvalid
	}
	if !carries(req.Labels, token.HubLabels) {
		return nil, bcode.ErrServiceKeyHubLabels
	}
	// The token is claimed by deleting it, which only one join can do, and
	// put back if the hub is refused.
	if err := h.Store.Delete(ctx, token); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrJoinTokenInvalid
		}
		return nil, err
	}
	putBack := func() {
		if err := h.Store.Add(ctx, token); err != nil {
			klog.Warningf("join token %s was not put back after hub %s was refused: %s", id, req.Name, err.Error())
		}
	}
	reach := h.Reach
	if reach == nil {
		reach = reachHub
	}
	if err := reach(ctx, &model.Hub{Name: req.Name, URL: req.URL, CABundle: req.CABundle}, req.Key); err != nil {
		putBack()
		klog.Infof("hub %s not joined, the portal cannot reach it at %s: %s", req.Name, req.URL, err.Error())
		return nil, bcode.ErrHubUnreachable.SetMessage("the Global Portal cannot reach the hub at " + req.URL + " with the key it brought: " + err.Error())
	}
	if _, err := h.CreateHub(ctx, apisv1.CreateHubRequest{
		Name: req.Name, Alias: req.Alias, Labels: req.Labels, URL: req.URL, Key: req.Key, CABundle: req.CABundle,
	}); err != nil {
		putBack()
		return nil, err
	}
	klog.Infof("hub %s joined with join token %s", req.Name, id)
	return h.TrustForHubs(ctx)
}

// JoinConfig is how a hub joins a portal by itself.
type JoinConfig struct {
	// PortalURL is the portal's address; https, or http on this machine.
	PortalURL string
	// Token is a join token from the portal's admin.
	Token string
	// Name, Alias, URL, Labels and CABundle are the hub as the portal lists it.
	Name     string
	Alias    string
	URL      string
	Labels   map[string]string
	CABundle string
	// AllowedFrom limits the key the hub makes for the portal to the
	// portal's networks.
	AllowedFrom []string
}

// JoinPortal adds this hub to a portal, once: it makes a service key for the
// portal, presents it with the join token, and trusts what the portal answers.
// A refused join leaves no key behind.
func (p *portalTrustServiceImpl) JoinPortal(ctx context.Context, cfg JoinConfig) error {
	t, err := p.trust(ctx)
	if err != nil {
		return err
	}
	if t.JoinedPortal == cfg.PortalURL {
		return nil
	}
	u, err := url.Parse(cfg.PortalURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname()))) {
		return fmt.Errorf("the portal URL %q must be https (http only for localhost)", cfg.PortalURL)
	}
	key, err := p.ServiceKeys.CreateServiceKey(ctx, "portal-join", apisv1.CreateServiceKeyRequest{
		Name: "portal", Scope: model.ServiceKeyScopePortal, AllowedFrom: cfg.AllowedFrom,
	})
	if err != nil {
		return err
	}
	trust, err := postJoin(ctx, cfg, key.Key)
	if err != nil {
		if derr := p.ServiceKeys.DeleteServiceKey(ctx, key.ID); derr != nil {
			klog.Warningf("removing service key %s after a refused join: %s", key.ID, derr.Error())
		}
		return err
	}
	trust.AllowNames = false
	trust.AllowedConnectors, trust.RequiredGroups = t.AllowedConnectors, t.RequiredGroups
	if _, err := p.UpdatePortalTrust(ctx, *trust); err != nil {
		return err
	}
	joined := model.NewPortalTrust()
	if err := p.Store.Get(ctx, joined); err != nil {
		return err
	}
	joined.JoinedPortal = cfg.PortalURL
	if err := p.Store.Put(ctx, joined); err != nil {
		return err
	}
	p.mu.Lock()
	p.cached = nil
	p.mu.Unlock()
	klog.Infof("joined the portal at %s as hub %s", cfg.PortalURL, cfg.Name)
	return nil
}

// JoinRefusedError is a portal answering a join with no: trying again with
// the same token will not change its mind.
type JoinRefusedError struct{ Reason string }

func (e *JoinRefusedError) Error() string { return "the portal refused the join: " + e.Reason }

func postJoin(ctx context.Context, cfg JoinConfig, key string) (*apisv1.PortalTrust, error) {
	body, err := json.Marshal(apisv1.JoinHubRequest{
		Token: cfg.Token, Name: cfg.Name, Alias: cfg.Alias, Labels: cfg.Labels, URL: cfg.URL, Key: key, CABundle: cfg.CABundle,
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, joinTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(cfg.PortalURL, "/")+"/api/v1/hub_join", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("joining the portal: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		reason := res.Status
		var b bcode.Bcode
		if json.NewDecoder(res.Body).Decode(&b) == nil && b.Message != "" {
			reason = b.Message
		}
		// A portal that cannot answer, or cannot reach this hub yet, may later.
		if res.StatusCode >= http.StatusInternalServerError {
			return nil, fmt.Errorf("joining the portal: %s", reason)
		}
		return nil, &JoinRefusedError{Reason: reason}
	}
	var trust apisv1.PortalTrust
	if err := json.NewDecoder(res.Body).Decode(&trust); err != nil {
		return nil, err
	}
	return &trust, nil
}
