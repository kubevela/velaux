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
	"crypto/tls"
	"crypto/x509"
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
	return h.CreateJoinTokenFor(ctx, creator, "", "")
}

// CreateJoinTokenFor makes a token only the hub name at url may join with;
// an empty name or url leaves that one open.
func (h *hubServiceImpl) CreateJoinTokenFor(ctx context.Context, creator, name, url string) (*apisv1.CreateJoinTokenResponse, error) {
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	secret, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	token := &model.JoinToken{ID: id, Hash: hashSecret(secret), Creator: creator, ExpiresAt: time.Now().Add(joinTokenLifetime), HubLabels: HubLabelsOf(ctx), Hub: name, URL: url}
	if err := h.Store.Add(ctx, token); err != nil {
		return nil, err
	}
	klog.Infof("join token %s made by %s", id, creator)
	return &apisv1.CreateJoinTokenResponse{Token: JoinTokenPrefix + id + "_" + secret, ExpiresAt: token.ExpiresAt}, nil
}

// RevokeJoinToken makes a join token unusable; one already used or unknown is
// no error.
func (h *hubServiceImpl) RevokeJoinToken(ctx context.Context, token string) error {
	id, _, ok := strings.Cut(strings.TrimPrefix(token, JoinTokenPrefix), "_")
	if !strings.HasPrefix(token, JoinTokenPrefix) || !ok || id == "" {
		return nil
	}
	if err := h.Store.Delete(ctx, &model.JoinToken{ID: id}); err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
		return err
	}
	return nil
}

// JoinTokenUnused is whether token is one a hub could still join with before
// it expires: made here and not yet used or revoked.
func (h *hubServiceImpl) JoinTokenUnused(ctx context.Context, token string) (bool, error) {
	id, _, ok := strings.Cut(strings.TrimPrefix(token, JoinTokenPrefix), "_")
	if !strings.HasPrefix(token, JoinTokenPrefix) || !ok || id == "" {
		return false, nil
	}
	if err := h.Store.Get(ctx, &model.JoinToken{ID: id}); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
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
	if (token.Hub != "" && req.Name != token.Hub) || (token.URL != "" && req.URL != token.URL) {
		klog.Infof("hub %s at %s refused: join token %s is for hub %s at %s", req.Name, req.URL, id, token.Hub, token.URL)
		return nil, bcode.ErrJoinTokenInvalid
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
	// PortalCABundle is the CA the portal's certificate is checked against,
	// when it is not one the system trusts.
	PortalCABundle string
}

// ErrNoJoinToken is a hub that has not joined its portal and has no token to
// join with yet.
var ErrNoJoinToken = errors.New("no join token yet")

// JoinPortal adds this hub to a portal: it makes a service key for the portal,
// presents it with the join token, and trusts what the portal answers. Once
// joined it joins again only when given another token, such as after the
// portal removed it, and the key it made for the earlier join goes. A refused
// join leaves no key behind.
func (p *portalTrustServiceImpl) JoinPortal(ctx context.Context, cfg JoinConfig) error {
	t, err := p.trust(ctx)
	if err != nil {
		return err
	}
	rejoin := t.JoinedPortal == cfg.PortalURL
	if rejoin && (cfg.Token == "" || t.JoinedWith == "" || hashSecret(cfg.Token) == t.JoinedWith) {
		return nil
	}
	u, err := url.Parse(cfg.PortalURL)
	if err != nil || u.Host == "" || (u.Scheme != schemeHTTPS && (u.Scheme != schemeHTTP || !isLoopback(u.Hostname()))) {
		return fmt.Errorf("the portal URL %q must be https (http only for localhost)", cfg.PortalURL)
	}
	client, err := portalClient(cfg.PortalCABundle)
	if err != nil {
		return err
	}
	if cfg.Token == "" {
		return ErrNoJoinToken
	}
	key, err := p.ServiceKeys.CreateServiceKey(ctx, "portal-join", apisv1.CreateServiceKeyRequest{
		Name: "portal", Scope: model.ServiceKeyScopePortal, AllowedFrom: cfg.AllowedFrom,
	})
	if err != nil {
		return err
	}
	trust, err := postJoin(ctx, client, cfg, key.Key)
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
	earlier := joined.JoinedKey
	joined.JoinedPortal, joined.JoinedWith, joined.JoinedKey = cfg.PortalURL, hashSecret(cfg.Token), key.ID
	if err := p.Store.Put(ctx, joined); err != nil {
		return err
	}
	if earlier != "" && earlier != key.ID {
		// The portal this hub joined before no longer holds it.
		if err := p.ServiceKeys.DeleteServiceKey(ctx, earlier); err != nil && !errors.Is(err, bcode.ErrServiceKeyNotFound) {
			klog.Warningf("removing service key %s made for an earlier join: %s", earlier, err.Error())
		}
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

func postJoin(ctx context.Context, client *http.Client, cfg JoinConfig, key string) (*apisv1.PortalTrust, error) {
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
	res, err := client.Do(req)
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

// portalClient calls the portal, checking its certificate against caBundle
// when one is given.
func portalClient(caBundle string) (*http.Client, error) {
	if caBundle == "" {
		return http.DefaultClient, nil
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(caBundle)) {
		return nil, errors.New("--portal-ca-bundle holds no PEM certificate")
	}
	return &http.Client{Transport: &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}, nil
}
