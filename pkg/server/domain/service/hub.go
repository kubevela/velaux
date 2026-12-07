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
	"net"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	velatypes "github.com/oam-dev/kubevela/apis/types"
	"sigs.k8s.io/yaml"

	"k8s.io/apimachinery/pkg/util/validation"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const (
	hubSecretPrefix = "velaux-hub-"
	hubSecretKey    = "key"
	// hubKeyExpiresAt is the annotation on a hub's key Secret saying when the
	// key ends, as the hub reported it.
	hubKeyExpiresAt = "velaux.oam.dev/key-expires-at"
	// hubKeyCreatedAt is the annotation saying when the hub made the key.
	hubKeyCreatedAt = "velaux.oam.dev/key-created-at"
	hubLabel        = "velaux.oam.dev/hub"
)

// HubService is a portal's list of hubs, and the key it reaches each with.
type HubService interface {
	ListHubs(ctx context.Context) (*apisv1.ListHubsResponse, error)
	GetHub(ctx context.Context, name string) (*apisv1.HubBase, error)
	CreateHub(ctx context.Context, req apisv1.CreateHubRequest) (*apisv1.HubBase, error)
	// GetHubSettings is how the portal lays out its hubs; hubs group by region until set.
	GetHubSettings(ctx context.Context) (*apisv1.HubSettings, error)
	UpdateHubSettings(ctx context.Context, req apisv1.HubSettings) (*apisv1.HubSettings, error)
	// UpdateReleasePath sets the steps releases are deployed and promoted through.
	UpdateReleasePath(ctx context.Context, steps []apisv1.ReleaseStep) (*apisv1.HubSettings, error)
	// TrustForHubs is what each hub's portal trust should hold for this
	// portal: its login provider and client, where users sign in through
	// one, and its key.
	TrustForHubs(ctx context.Context) (*apisv1.PortalTrust, error)
	// CreateJoinToken makes a token one hub may join the portal with.
	CreateJoinToken(ctx context.Context, creator string) (*apisv1.CreateJoinTokenResponse, error)
	// CreateJoinTokenFor makes a token only the hub name at url may join with.
	CreateJoinTokenFor(ctx context.Context, creator, name, url string) (*apisv1.CreateJoinTokenResponse, error)
	// RevokeJoinToken makes a join token unusable; one already used or
	// unknown is no error.
	RevokeJoinToken(ctx context.Context, token string) error
	// JoinTokenUnused is whether token is one a hub could still join with
	// before it expires: made here and not yet used or revoked.
	JoinTokenUnused(ctx context.Context, token string) (bool, error)
	// JoinHub adds the hub a join token is presented for.
	JoinHub(ctx context.Context, req apisv1.JoinHubRequest) (*apisv1.PortalTrust, error)
	UpdateHub(ctx context.Context, name string, req apisv1.UpdateHubRequest) (*apisv1.HubBase, error)
	DeleteHub(ctx context.Context, name string) error
	// HubConnection is what the portal reaches a hub with: its record and key.
	HubConnection(ctx context.Context, name string) (*model.Hub, string, error)
	// CheckHubs reads every hub's system info once, with its key and no user.
	CheckHubs(ctx context.Context)
	// GetAs reads path on a hub as user, with the hub's key, into out.
	GetAs(ctx context.Context, hub, path, user string, out interface{}) error
	// CallAs calls path on a hub as user, with the hub's key, sending body
	// as JSON where it is not nil and reading the answer into out.
	CallAs(ctx context.Context, hub, method, path, user string, body, out interface{}) error
	// RunHealthChecks checks every hub now and then every interval, until ctx ends.
	RunHealthChecks(ctx context.Context, interval time.Duration)
	// MarkClosed marks the hubs user is in none of the required groups of.
	MarkClosed(ctx context.Context, user string, hubs []apisv1.HubBase) error
	// ClosedTo is the refusal of a hub user is in none of the required
	// groups of, or nil for one they may try.
	ClosedTo(ctx context.Context, hub, user string) error
	// HubRefusedGroups reads again, soon, what a hub that refused someone for
	// their groups requires.
	HubRefusedGroups(hub string)
}

type hubServiceImpl struct {
	Store      datastore.DataStore `inject:"datastore"`
	KubeClient client.Client       `inject:"kubeClient"`
	// Namespace holds each hub's key Secret: the portal's datastore namespace.
	Namespace string
	// RenewAt is how far through its life, in percent, a hub's key is
	// replaced; zero is DefaultHubKeyRenewAt.
	RenewAt int
	// Identity proves to hubs who the portal is calling for.
	Identity PortalIdentityService `inject:""`
	// SysService says how users sign in to the portal.
	SysService SystemInfoService `inject:""`
	// Reach is nil if the portal can call hub with key; nil is reachHub.
	Reach func(ctx context.Context, hub *model.Hub, key string) error

	healthMu sync.Mutex
	health   map[string]apisv1.HubHealth
	// trustIssues are where each hub's portal trust differs from what this
	// portal needs, as last checked.
	trustIssues map[string][]string
	// keyEnds is when each hub's key ends, as last read from its Secret; the
	// zero time is a key with no end.
	keyEnds map[string]time.Time
	// requiredGroups are the groups each hub requires of people the portal
	// signs in, as last checked; a hub missing is one not known.
	requiredGroups map[string][]string
	// rereadAt is when each hub's trust was last read after a refusal.
	rereadAt map[string]time.Time
}

// NewHubService is the hub registry, keeping keys in Secrets in namespace.
func NewHubService(namespace string, renewAt int) HubService {
	return &hubServiceImpl{Namespace: namespace, RenewAt: renewAt}
}

// hubLabelsKey holds, in a request's context, the labels the hubs key it came
// with is limited to.
type hubLabelsKey struct{}

// WithHubLabels limits what ctx may see and change to hubs carrying every
// one of labels (key=value).
func WithHubLabels(ctx context.Context, labels []string) context.Context {
	if len(labels) == 0 {
		return ctx
	}
	return context.WithValue(ctx, hubLabelsKey{}, labels)
}

// HubLabelsOf is the labels ctx is limited to; nil is every hub.
func HubLabelsOf(ctx context.Context) []string {
	labels, _ := ctx.Value(hubLabelsKey{}).([]string)
	return labels
}

// carries is labels holding every one of want (key=value).
func carries(labels map[string]string, want []string) bool {
	for _, w := range want {
		k, v, _ := strings.Cut(w, "=")
		if got, ok := labels[k]; !ok || got != v {
			return false
		}
	}
	return true
}

func (h *hubServiceImpl) ListHubs(ctx context.Context) (*apisv1.ListHubsResponse, error) {
	entities, err := h.Store.List(ctx, &model.Hub{}, nil)
	if err != nil {
		return nil, err
	}
	resp := &apisv1.ListHubsResponse{Hubs: []apisv1.HubBase{}}
	for _, e := range entities {
		if hub := e.(*model.Hub); carries(hub.Labels, HubLabelsOf(ctx)) {
			resp.Hubs = append(resp.Hubs, h.base(hub))
		}
	}
	// Sorted here: not every datastore sorts by a field other than its own.
	sort.Slice(resp.Hubs, func(i, j int) bool { return resp.Hubs[i].Name < resp.Hubs[j].Name })
	return resp, nil
}

func (h *hubServiceImpl) GetHub(ctx context.Context, name string) (*apisv1.HubBase, error) {
	hub, err := h.get(ctx, name)
	if err != nil {
		return nil, err
	}
	base := h.base(hub)
	return &base, nil
}

func (h *hubServiceImpl) CreateHub(ctx context.Context, req apisv1.CreateHubRequest) (*apisv1.HubBase, error) {
	if err := checkHub(req.URL, req.Key, true); err != nil {
		return nil, err
	}
	if err := checkLabels(req.Labels); err != nil {
		return nil, err
	}
	if !carries(req.Labels, HubLabelsOf(ctx)) {
		return nil, bcode.ErrServiceKeyHubLabels
	}
	hub := &model.Hub{Name: req.Name, Alias: req.Alias, Labels: req.Labels, URL: hubURL(req.URL), CABundle: req.CABundle}
	if err := h.Store.Add(ctx, hub); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrHubExists
		}
		return nil, err
	}
	if err := h.putKey(ctx, req.Name, req.Key, nil); err != nil {
		_ = h.Store.Delete(ctx, hub)
		return nil, err
	}
	base := h.base(hub)
	return &base, nil
}

func (h *hubServiceImpl) UpdateHub(ctx context.Context, name string, req apisv1.UpdateHubRequest) (*apisv1.HubBase, error) {
	if err := checkHub(req.URL, req.Key, false); err != nil {
		return nil, err
	}
	if err := checkLabels(req.Labels); err != nil {
		return nil, err
	}
	hub, err := h.get(ctx, name)
	if err != nil {
		return nil, err
	}
	if !carries(req.Labels, HubLabelsOf(ctx)) {
		return nil, bcode.ErrServiceKeyHubLabels
	}
	hub.Alias, hub.Labels, hub.URL, hub.CABundle = req.Alias, req.Labels, hubURL(req.URL), req.CABundle
	if err := h.Store.Put(ctx, hub); err != nil {
		return nil, err
	}
	if req.Key != "" {
		if err := h.putKey(ctx, name, req.Key, nil); err != nil {
			return nil, err
		}
		h.forgetKeyEnd(name)
	}
	base := h.base(hub)
	return &base, nil
}

func (h *hubServiceImpl) DeleteHub(ctx context.Context, name string) error {
	hub, err := h.get(ctx, name)
	if err != nil {
		return err
	}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: h.Namespace, Name: hubSecretPrefix + name}}
	if err := h.KubeClient.Delete(ctx, secret); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	h.healthMu.Lock()
	delete(h.health, name)
	delete(h.keyEnds, name)
	delete(h.trustIssues, name)
	delete(h.requiredGroups, name)
	h.healthMu.Unlock()
	return h.Store.Delete(ctx, hub)
}

func (h *hubServiceImpl) HubConnection(ctx context.Context, name string) (*model.Hub, string, error) {
	hub, err := h.get(ctx, name)
	if err != nil {
		return nil, "", err
	}
	var secret corev1.Secret
	if err := h.KubeClient.Get(ctx, client.ObjectKey{Namespace: h.Namespace, Name: hubSecretPrefix + name}, &secret); err != nil {
		return nil, "", err
	}
	return hub, string(secret.Data[hubSecretKey]), nil
}

// get is a hub by name; one outside the labels ctx is limited to is not found.
func (h *hubServiceImpl) get(ctx context.Context, name string) (*model.Hub, error) {
	hub := &model.Hub{Name: name}
	if err := h.Store.Get(ctx, hub); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrHubNotFound
		}
		return nil, err
	}
	if !carries(hub.Labels, HubLabelsOf(ctx)) {
		return nil, bcode.ErrHubNotFound
	}
	return hub, nil
}

// putKey stores a hub's key, and when it was made and ends where the hub has
// said; known is nil where it has not.
func (h *hubServiceImpl) putKey(ctx context.Context, name, key string, known *apisv1.ServiceKeyBase) error {
	annotations := map[string]string{}
	if known != nil {
		annotations[hubKeyExpiresAt] = keyNeverEnds
		if !known.ExpiresAt.IsZero() {
			annotations[hubKeyExpiresAt] = known.ExpiresAt.UTC().Format(time.RFC3339)
		}
		if !known.CreateTime.IsZero() {
			annotations[hubKeyCreatedAt] = known.CreateTime.UTC().Format(time.RFC3339)
		}
	}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Namespace:   h.Namespace,
		Name:        hubSecretPrefix + name,
		Labels:      map[string]string{hubLabel: name},
		Annotations: annotations,
	}}
	var existing corev1.Secret
	err := h.KubeClient.Get(ctx, client.ObjectKeyFromObject(secret), &existing)
	switch {
	case apierrors.IsNotFound(err):
		secret.Data = map[string][]byte{hubSecretKey: []byte(key)}
		return h.KubeClient.Create(ctx, secret)
	case err != nil:
		return err
	}
	existing.Data = map[string][]byte{hubSecretKey: []byte(key)}
	existing.Annotations = annotations
	return h.KubeClient.Update(ctx, &existing)
}

// KeyID is the id a service key carries after its prefix; empty if none.
func KeyID(key string) string {
	id, _, _ := strings.Cut(strings.TrimPrefix(key, ServiceKeyPrefix), "_")
	return id
}

// checkHub refuses anything but a hub's origin and, where required, one of its
// service keys. A hub's VelaUX is always served from the root of its address,
// over https: the portal sends the hub's key with every call. Plain http is
// let through only to this machine.
func checkHub(rawURL, key string, keyRequired bool) error {
	if (keyRequired || key != "") && !strings.HasPrefix(key, ServiceKeyPrefix) {
		return bcode.ErrHubKeyInvalid
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS) || u.Host == "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" {
		return bcode.ErrHubURLInvalid
	}
	if u.Scheme == schemeHTTP && !isLoopback(u.Hostname()) {
		return bcode.ErrHubURLInvalid
	}
	return nil
}

// schemeHTTP and schemeHTTPS are the URL schemes of a web address.
const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

// isLoopback is a host that names this machine.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// checkLabels holds hub labels to Kubernetes label syntax.
func checkLabels(labels map[string]string) error {
	for k, v := range labels {
		if len(validation.IsQualifiedName(k)) > 0 || len(validation.IsValidLabelValue(v)) > 0 {
			return bcode.ErrHubLabelInvalid
		}
	}
	return nil
}

// settings is the portal's settings record, with its defaults if none is kept.
func (h *hubServiceImpl) settings(ctx context.Context) (*model.HubSettings, error) {
	s := model.NewHubSettings()
	if err := h.Store.Get(ctx, s); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			s.GroupBy = "region"
			return s, nil
		}
		return nil, err
	}
	return s, nil
}

func (h *hubServiceImpl) saveSettings(ctx context.Context, s *model.HubSettings) (*apisv1.HubSettings, error) {
	if err := h.Store.Put(ctx, s); err != nil {
		if !errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, err
		}
		if err := h.Store.Add(ctx, s); err != nil {
			return nil, err
		}
	}
	return settingsDTO(s), nil
}

func settingsDTO(s *model.HubSettings) *apisv1.HubSettings {
	out := &apisv1.HubSettings{GroupBy: s.GroupBy}
	for _, step := range s.ReleasePath {
		out.ReleasePath = append(out.ReleasePath, apisv1.ReleaseStep{Name: step.Name, Labels: step.Labels})
	}
	return out
}

func (h *hubServiceImpl) GetHubSettings(ctx context.Context) (*apisv1.HubSettings, error) {
	s, err := h.settings(ctx)
	if err != nil {
		return nil, err
	}
	return settingsDTO(s), nil
}

func (h *hubServiceImpl) UpdateHubSettings(ctx context.Context, req apisv1.HubSettings) (*apisv1.HubSettings, error) {
	if req.GroupBy != "" && len(validation.IsQualifiedName(req.GroupBy)) > 0 {
		return nil, bcode.ErrHubLabelInvalid
	}
	s, err := h.settings(ctx)
	if err != nil {
		return nil, err
	}
	s.GroupBy = req.GroupBy
	return h.saveSettings(ctx, s)
}

func (h *hubServiceImpl) UpdateReleasePath(ctx context.Context, steps []apisv1.ReleaseStep) (*apisv1.HubSettings, error) {
	names := map[string]bool{}
	path := make([]model.ReleaseStep, 0, len(steps))
	for _, step := range steps {
		if step.Name == "" || names[step.Name] || len(step.Labels) == 0 {
			return nil, bcode.ErrReleasePathInvalid
		}
		names[step.Name] = true
		for _, l := range step.Labels {
			if _, _, ok := parseHubLabel(l); !ok {
				return nil, bcode.ErrReleasePathInvalid
			}
		}
		path = append(path, model.ReleaseStep{Name: step.Name, Labels: step.Labels})
	}
	s, err := h.settings(ctx)
	if err != nil {
		return nil, err
	}
	s.ReleasePath = path
	return h.saveSettings(ctx, s)
}

// parseHubLabel is l, key=value, split, if both halves are valid label syntax.
func parseHubLabel(l string) (string, string, bool) {
	k, v, ok := strings.Cut(l, "=")
	if !ok || len(validation.IsQualifiedName(k)) > 0 || len(validation.IsValidLabelValue(v)) > 0 {
		return "", "", false
	}
	return k, v, true
}

// stepOf is the first step on path whose labels a hub with labels carries,
// or -1 for none.
func stepOf(path []apisv1.ReleaseStep, labels map[string]string) int {
	for i, step := range path {
		all := true
		for _, l := range step.Labels {
			if k, v, _ := strings.Cut(l, "="); labels[k] != v {
				all = false
				break
			}
		}
		if all {
			return i
		}
	}
	return -1
}

func hubURL(raw string) string {
	return strings.TrimRight(raw, "/")
}

// base is a hub as the API shows it, with its last health check.
func (h *hubServiceImpl) base(hub *model.Hub) apisv1.HubBase {
	b := apisv1.HubBase{
		Name: hub.Name, Alias: hub.Alias, Labels: hub.Labels, URL: hub.URL, CABundle: hub.CABundle,
		CreateTime: hub.CreateTime, UpdateTime: hub.UpdateTime,
	}
	h.healthMu.Lock()
	defer h.healthMu.Unlock()
	if health, ok := h.health[hub.Name]; ok {
		b.Health = &health
	}
	b.TrustIssues, b.TrustChecked = h.trustIssues[hub.Name]
	b.RequiredGroups = h.requiredGroups[hub.Name]
	if end, ok := h.keyEnds[hub.Name]; ok {
		if end.IsZero() {
			b.KeyNeverEnds = true
		} else {
			b.KeyExpiresAt = &end
		}
	}
	return b
}

func (h *hubServiceImpl) TrustForHubs(ctx context.Context) (*apisv1.PortalTrust, error) {
	key, err := h.Identity.PublicKey(ctx)
	if err != nil {
		return nil, err
	}
	trust := &apisv1.PortalTrust{PortalKey: key}
	info, err := h.SysService.Get(ctx)
	if err != nil {
		return nil, err
	}
	if info.LoginType != model.LoginTypeDex {
		return trust, nil
	}
	var secret corev1.Secret
	err = h.KubeClient.Get(utils.AsVelaUXAdmin(ctx), client.ObjectKey{Namespace: velatypes.DefaultKubeVelaNS, Name: DexConfigSecret}, &secret)
	switch {
	case apierrors.IsNotFound(err):
		return trust, nil
	case err != nil:
		return nil, err
	}
	var dex model.DexConfig
	if err := yaml.Unmarshal(secret.Data[secretDexConfigKey], &dex); err != nil {
		return nil, err
	}
	if dex.Issuer != "" && len(dex.StaticClients) > 0 {
		trust.Issuer, trust.Audience = dex.Issuer, dex.StaticClients[0].ID
	}
	return trust, nil
}
