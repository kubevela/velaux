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
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// hubCheckTimeout bounds one hub's health check, so one slow hub holds up no other.
const hubCheckTimeout = 10 * time.Second

var (
	transportsMu sync.Mutex
	transports   = map[string]http.RoundTripper{}
)

// HubTransport is the round tripper a portal reaches hub with, trusting the
// hub's CA bundle if it has one. Kept per hub and CA, so connections are reused.
func HubTransport(hub *model.Hub) (http.RoundTripper, error) {
	id := hub.Name + "\x00" + hub.CABundle
	transportsMu.Lock()
	defer transportsMu.Unlock()
	if t, ok := transports[id]; ok {
		return t, nil
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 60 * time.Second
	if hub.CABundle != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(hub.CABundle)) {
			return nil, errors.New("the hub's CA bundle holds no certificate")
		}
		t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	transports[id] = t
	return t, nil
}

func (h *hubServiceImpl) CheckHubs(ctx context.Context) {
	entities, err := h.Store.List(ctx, &model.Hub{}, &datastore.ListOptions{})
	if err != nil {
		klog.Errorf("listing hubs to check: %s", err)
		return
	}
	var wg sync.WaitGroup
	want, err := h.TrustForHubs(ctx)
	if err != nil {
		klog.Warningf("working out what hubs should trust, so not checking it: %s", err.Error())
	}
	for _, e := range entities {
		name := e.(*model.Hub).Name
		wg.Add(1)
		go func() {
			defer wg.Done()
			health := h.check(ctx, name)
			if health.Reachable {
				if err := h.renewKey(ctx, name); err != nil {
					klog.Warningf("renewing the portal's key for hub %s: %s", name, err.Error())
				}
				if want != nil {
					if err := h.checkTrust(ctx, name, want); err != nil {
						klog.Warningf("checking what hub %s trusts: %s", name, err.Error())
					}
				}
			}
			h.record(name, health)
		}()
	}
	wg.Wait()
}

func (h *hubServiceImpl) RunHealthChecks(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		h.CheckHubs(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// check reads a hub's system info with its key and no user, the one call a
// key may make without naming one.
func (h *hubServiceImpl) check(ctx context.Context, name string) apisv1.HubHealth {
	health := apisv1.HubHealth{CheckedAt: time.Now()}
	hub, key, err := h.HubConnection(ctx, name)
	if err != nil {
		health.Error = err.Error()
		return health
	}
	info, err := systemInfo(ctx, hub, key)
	if err != nil {
		health.Error = err.Error()
		return health
	}
	health.Reachable = true
	seen := health.CheckedAt
	health.LastSeen = &seen
	health.KubeVelaVersion = info.SystemVersion.KubeVelaVersion
	return health
}

// reachHub is nil if the portal can read hub's system info with key.
func reachHub(ctx context.Context, hub *model.Hub, key string) error {
	_, err := systemInfo(ctx, hub, key)
	return err
}

// systemInfo is hub's system info, read with key.
func systemInfo(ctx context.Context, hub *model.Hub, key string) (*apisv1.SystemInfoResponse, error) {
	transport, err := HubTransport(hub)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, hubCheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hub.URL+"/api/v1/system_info", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, errors.New("the hub refused the portal's service key")
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the hub answered %s", res.Status)
	}
	var info apisv1.SystemInfoResponse
	if err := json.NewDecoder(res.Body).Decode(&info); err != nil {
		return nil, errors.New("the hub's system info could not be read: " + err.Error())
	}
	return &info, nil
}

// record keeps a check, carrying over when the hub was last seen and the
// version it last reported while it is down.
func (h *hubServiceImpl) record(name string, health apisv1.HubHealth) {
	h.healthMu.Lock()
	defer h.healthMu.Unlock()
	if h.health == nil {
		h.health = map[string]apisv1.HubHealth{}
	}
	if prev, ok := h.health[name]; ok && !health.Reachable {
		health.LastSeen = prev.LastSeen
		if health.KubeVelaVersion == "" {
			health.KubeVelaVersion = prev.KubeVelaVersion
		}
	}
	h.health[name] = health
}

// DefaultHubKeyRenewAt is how far through its life, in percent, a hub's key is
// replaced where the portal is not configured otherwise.
const DefaultHubKeyRenewAt = 67

// renewAt is how far through its life a key may get before it is replaced.
func (h *hubServiceImpl) renewAt() int {
	if h.RenewAt <= 0 || h.RenewAt >= 100 {
		return DefaultHubKeyRenewAt
	}
	return h.RenewAt
}

// dueForRenewal is a key made at start and ending at end that is RenewAt
// percent or more through its life. A key whose start is not known is taken
// to have lived DefaultServiceKeyLifetime.
func (h *hubServiceImpl) dueForRenewal(start, end time.Time) bool {
	if end.IsZero() {
		return false
	}
	if start.IsZero() || !start.Before(end) {
		start = end.Add(-DefaultServiceKeyLifetime)
	}
	life := end.Sub(start)
	return time.Since(start) >= life*time.Duration(h.renewAt())/100
}

// setKeyEnd records when a hub's key ends; zero is a key with no end.
func (h *hubServiceImpl) setKeyEnd(name string, end time.Time) {
	h.healthMu.Lock()
	defer h.healthMu.Unlock()
	if h.keyEnds == nil {
		h.keyEnds = map[string]time.Time{}
	}
	h.keyEnds[name] = end
}

// forgetKeyEnd is a hub's key end and trust no longer known, as when its key
// changes.
func (h *hubServiceImpl) forgetKeyEnd(name string) {
	h.healthMu.Lock()
	defer h.healthMu.Unlock()
	delete(h.keyEnds, name)
	delete(h.trustIssues, name)
	delete(h.requiredGroups, name)
}

// checkTrust records where what a hub trusts its portal with differs from
// what this portal needs, as want says. A hub too old to say is not flagged.
func (h *hubServiceImpl) checkTrust(ctx context.Context, name string, want *apisv1.PortalTrust) error {
	hub, key, err := h.HubConnection(ctx, name)
	if err != nil {
		return err
	}
	var got apisv1.PortalTrust
	found, err := h.keyCall(ctx, hub, key, http.MethodGet, "/api/v1/service_keys/self/trust", &got)
	if err != nil {
		return err
	}
	issues := []string{}
	if found {
		if want.Issuer != "" && (got.Issuer != want.Issuer || got.Audience != want.Audience) {
			issues = append(issues, "does not trust this portal's login provider, so refuses everyone signed in with it")
		}
		if got.PortalKey != want.PortalKey {
			issues = append(issues, "does not trust this portal's key, so refuses everyone with a local account here")
		}
		if got.AllowNames {
			issues = append(issues, "lets the portal name users without proof of who they are")
		}
		if got.PortalRoles == model.PortalRolesAll {
			issues = append(issues, "takes every platform role, admin included, on this portal's word, so whoever controls this portal controls it")
		}
	}
	h.healthMu.Lock()
	defer h.healthMu.Unlock()
	if !found {
		delete(h.trustIssues, name)
		delete(h.requiredGroups, name)
		return nil
	}
	if h.trustIssues == nil {
		h.trustIssues = map[string][]string{}
		h.requiredGroups = map[string][]string{}
	}
	h.trustIssues[name] = issues
	h.requiredGroups[name] = got.RequiredGroups
	return nil
}

// keyNeverEnds marks, on a key's Secret, a key the hub says has no end.
const keyNeverEnds = "never"

// renewKey learns when a hub's key was made and ends, asking the hub if its
// Secret does not say, and has the hub replace the key once it is RenewAt
// percent through its life. A hub too old to say is left alone.
func (h *hubServiceImpl) renewKey(ctx context.Context, name string) error {
	hub, key, err := h.HubConnection(ctx, name)
	if err != nil {
		return err
	}
	var secret corev1.Secret
	if err := h.KubeClient.Get(ctx, client.ObjectKey{Namespace: h.Namespace, Name: hubSecretPrefix + name}, &secret); err != nil {
		return err
	}
	known := secret.Annotations[hubKeyExpiresAt]
	end, _ := time.Parse(time.RFC3339, known)
	start, _ := time.Parse(time.RFC3339, secret.Annotations[hubKeyCreatedAt])
	if known == "" || (known != keyNeverEnds && start.IsZero()) {
		var self apisv1.ServiceKeyBase
		found, err := h.keyCall(ctx, hub, key, http.MethodGet, "/api/v1/service_keys/self", &self)
		if err != nil || !found {
			return err
		}
		start, end = self.CreateTime, self.ExpiresAt
		if err := h.putKey(ctx, name, key, &self); err != nil {
			return err
		}
	}
	if h.dueForRenewal(start, end) {
		var rotated apisv1.CreateServiceKeyResponse
		found, err := h.keyCall(ctx, hub, key, http.MethodPost, "/api/v1/service_keys/self/rotate", &rotated)
		if err != nil || !found {
			return err
		}
		if err := h.putKey(ctx, name, rotated.Key, &rotated.ServiceKeyBase); err != nil {
			return fmt.Errorf("hub %s gave a new key (%s) the portal could not keep, and the old one ends within the hour; mint a new key on the hub: %w", name, rotated.ID, err)
		}
		klog.Infof("the portal's key for hub %s was replaced; the new one ends %s", name, rotated.ExpiresAt.Format(time.RFC3339))
		end = rotated.ExpiresAt
	}
	h.setKeyEnd(name, end)
	return nil
}

// keyCall makes a call a key makes as itself, naming no user, decoding the
// answer into out. found is false where the hub has no such call.
func (h *hubServiceImpl) keyCall(ctx context.Context, hub *model.Hub, key, method, path string, out interface{}) (found bool, err error) {
	transport, err := HubTransport(hub)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, hubCheckTimeout)
	defer cancel()
	var body io.Reader
	if method != http.MethodGet {
		body = strings.NewReader("{}")
	}
	req, err := http.NewRequestWithContext(ctx, method, hub.URL+path, body)
	if err != nil {
		return false, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return false, nil
	case res.StatusCode != http.StatusOK:
		return false, fmt.Errorf("%s %s: hub answered %d", method, path, res.StatusCode)
	}
	return true, json.NewDecoder(res.Body).Decode(out)
}
