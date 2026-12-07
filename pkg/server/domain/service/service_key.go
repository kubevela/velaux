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
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// ServiceKeyPrefix starts every service key, so a leaked one is easy to find.
const ServiceKeyPrefix = "vsk_"

// serviceKeyUseInterval is how stale a key's last use may get before a use is
// recorded, so a busy key isn't a write on every request.
const serviceKeyUseInterval = time.Minute

// DefaultServiceKeyLifetime is how long a service key lives where VelaUX is
// not configured otherwise.
const DefaultServiceKeyLifetime = 90 * 24 * time.Hour

// serviceKeyRotationOverlap is how long a rotated key keeps working, for calls
// already under way with it.
const serviceKeyRotationOverlap = time.Hour

// ServiceKeyService manages the keys machines use to call VelaUX.
type ServiceKeyService interface {
	CreateServiceKey(ctx context.Context, creator string, req apisv1.CreateServiceKeyRequest) (*apisv1.CreateServiceKeyResponse, error)
	ListServiceKeys(ctx context.Context) (*apisv1.ListServiceKeysResponse, error)
	DeleteServiceKey(ctx context.Context, id string) error
	// RotateServiceKey replaces key id with a new key with the same name,
	// scope and networks, and ends the old one serviceKeyRotationOverlap later.
	RotateServiceKey(ctx context.Context, id string) (*apisv1.CreateServiceKeyResponse, error)
	// GetServiceKey is the key with id, without its secret.
	GetServiceKey(ctx context.Context, id string) (*apisv1.ServiceKeyBase, error)
	// VerifyServiceKey is the key a token names, if the token is that key's,
	// unexpired, of a known scope and used from a network it allows. from is
	// the caller's address.
	VerifyServiceKey(ctx context.Context, token, from string) (*model.ServiceKey, error)
}

type serviceKeyServiceImpl struct {
	Store datastore.DataStore `inject:"datastore"`
	// Lifetime is the longest a key lives, and how long one lives unless
	// asked for less; zero is DefaultServiceKeyLifetime.
	Lifetime time.Duration
	// Portal is whether this VelaUX is a Global Portal, whose personal keys
	// may also manage its hubs and be limited to some of them.
	Portal bool
}

// NewServiceKeyService makes keys living at most lifetime, on a Global Portal
// when portal is true.
func NewServiceKeyService(lifetime time.Duration, portal bool) ServiceKeyService {
	return &serviceKeyServiceImpl{Lifetime: lifetime, Portal: portal}
}

func (s *serviceKeyServiceImpl) lifetime() time.Duration {
	if s.Lifetime <= 0 {
		return DefaultServiceKeyLifetime
	}
	return s.Lifetime
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// knownScope is a scope a key may be made with.
func knownScope(scope string) bool {
	switch scope {
	case model.ServiceKeyScopePortal, model.ServiceKeyScopePersonal, model.ServiceKeyScopeService:
		return true
	}
	return false
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (s *serviceKeyServiceImpl) CreateServiceKey(ctx context.Context, creator string, req apisv1.CreateServiceKeyRequest) (*apisv1.CreateServiceKeyResponse, error) {
	if !knownScope(req.Scope) {
		return nil, bcode.ErrServiceKeyScope
	}
	if err := s.checkKeysOn(ctx, req.Scope); err != nil {
		return nil, err
	}
	allowed, err := allowedNetworks(req.AllowedFrom)
	if err != nil {
		return nil, err
	}
	held, err := keyLimits(ctx, s.Store, req, s.Portal)
	if err != nil {
		return nil, err
	}
	if err := s.checkAccount(ctx, req); err != nil {
		return nil, err
	}
	expires := req.ExpiresAt
	latest := time.Now().Add(s.lifetime())
	if expires.IsZero() {
		expires = latest
	} else if expires.After(latest.Add(time.Minute)) {
		return nil, bcode.ErrServiceKeyExpiry
	}
	return s.addKey(ctx, &model.ServiceKey{Name: req.Name, Scope: req.Scope, Creator: creator, ExpiresAt: expires, AllowedFrom: allowed, Account: req.Account, Permissions: held.Sets, Rules: held.Rules, HubLabels: held.HubLabels})
}

// checkKeysOn is nil unless a key of scope is a personal or service key and
// that kind is switched off here. Portal access keys carry a Global Portal's
// calls, not a script's, so they are never switched off.
func (s *serviceKeyServiceImpl) checkKeysOn(ctx context.Context, scope string) error {
	if scope == model.ServiceKeyScopePortal {
		return nil
	}
	access, err := machineAccess(ctx, s.Store)
	if err != nil {
		return err
	}
	switch {
	case scope == model.ServiceKeyScopePersonal && access.PersonalKeysOff:
		return bcode.ErrPersonalKeysOff
	case scope == model.ServiceKeyScopeService && access.ServiceKeysOff:
		return bcode.ErrServiceKeysOff
	}
	return nil
}

// checkHolder is nil if the user a key acts as is still the one it was made
// for: a personal key's maker, or a service key's account, enabled, existing
// since before the key and, for an account, still a service account made here.
// It is checked here, not only in the role filter, since some routes (the
// portal's reads across hubs) have none.
// A key never passes to a later user of the same name.
func (s *serviceKeyServiceImpl) checkHolder(ctx context.Context, key *model.ServiceKey) error {
	var name string
	switch key.Scope {
	case model.ServiceKeyScopePersonal:
		name = key.Creator
	case model.ServiceKeyScopeService:
		name = key.Account
	default:
		return nil
	}
	user := &model.User{Name: name}
	if err := s.Store.Get(ctx, user); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			klog.Warningf("service key %s refused: %q no longer exists", key.ID, name)
			return bcode.ErrServiceKeyInvalid
		}
		return err
	}
	if user.Disabled {
		return bcode.ErrUserDisabled
	}
	if user.CreateTime.After(key.CreateTime) {
		klog.Warningf("service key %s refused: %q was made again after the key", key.ID, name)
		return bcode.ErrServiceKeyInvalid
	}
	if key.Scope == model.ServiceKeyScopeService && (!user.Service || user.FromPortal) {
		klog.Warningf("service key %s refused: %q is not a service account made here", key.ID, name)
		return bcode.ErrServiceKeyInvalid
	}
	return nil
}

// checkAccount is nil if a service key names a service account made here
// and any other key names none.
func (s *serviceKeyServiceImpl) checkAccount(ctx context.Context, req apisv1.CreateServiceKeyRequest) error {
	return s.checkAccountFor(ctx, req, false)
}

// checkAccountFor is checkAccount for an installed integration's rule when
// installed, the only one that may act as an installed account.
func (s *serviceKeyServiceImpl) checkAccountFor(ctx context.Context, req apisv1.CreateServiceKeyRequest, installed bool) error {
	if req.Scope != model.ServiceKeyScopeService {
		if req.Account != "" {
			return bcode.ErrServiceKeyAccount
		}
		return nil
	}
	if req.Account == "" {
		return bcode.ErrServiceKeyAccount
	}
	account := &model.User{Name: req.Account}
	if err := s.Store.Get(ctx, account); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrServiceKeyAccount
		}
		return err
	}
	if !account.Service || account.FromPortal {
		return bcode.ErrServiceKeyAccount
	}
	if account.Installed && !installed {
		return bcode.ErrTokenAccountInstalled
	}
	return nil
}

// keyHeldTo is what a personal or service key is held to.
type keyHeldTo struct {
	Sets      []string
	Rules     []model.PermissionRule
	HubLabels []string
}

// keyLimits is what req's key is held to: its sets, old names mapped to
// theirs, each existing here and the hub sets only on a Global Portal, and its
// own rules; at least one set or rule. A portal key names none.
func keyLimits(ctx context.Context, store datastore.DataStore, req apisv1.CreateServiceKeyRequest, portal bool) (keyHeldTo, error) {
	var held keyHeldTo
	if req.Scope == model.ServiceKeyScopePortal {
		if len(req.Permissions) > 0 || len(req.Rules) > 0 || len(req.HubLabels) > 0 {
			return held, bcode.ErrServiceKeyPermissions
		}
		return held, nil
	}
	want := map[string]bool{}
	for name := range uniq(req.Permissions) {
		if name != "" {
			want[KeySetFor(name)] = true
		}
	}
	if len(want)+len(req.Rules) == 0 || (!portal && len(req.HubLabels) > 0) {
		return held, bcode.ErrServiceKeyPermissions
	}
	for _, r := range req.Rules {
		if !validRule(r) {
			return held, bcode.ErrServiceKeyPermissions
		}
	}
	for name := range want {
		if !portal && hubManagementSets[name] {
			return held, bcode.ErrServiceKeyPermissions
		}
		if err := permissionSetExists(ctx, store, name); err != nil {
			return held, err
		}
		held.Sets = append(held.Sets, name)
	}
	sort.Strings(held.Sets)
	if len(req.Rules) > 0 {
		held.Rules = modelRules(req.Rules)
	}
	var err error
	held.HubLabels, err = hubLabels(req.HubLabels)
	return held, err
}

// hubLabels is each of in as a trimmed key=value.
func hubLabels(in []string) ([]string, error) {
	var out []string
	for _, l := range in {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if !ok || strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			return nil, bcode.ErrServiceKeyPermissions
		}
		out = append(out, strings.TrimSpace(k)+"="+strings.TrimSpace(v))
	}
	return out, nil
}

// uniq is the distinct, trimmed values of in.
func uniq(in []string) map[string]bool {
	out := map[string]bool{}
	for _, v := range in {
		out[strings.TrimSpace(v)] = true
	}
	return out
}

// addKey stores key with a new id and secret, and returns it with the secret.
// successorID is the ID of the key id is rotated to.
func successorID(id string) string {
	sum := sha256.Sum256([]byte("rotated:" + id))
	return hex.EncodeToString(sum[:8])
}

func (s *serviceKeyServiceImpl) addKey(ctx context.Context, key *model.ServiceKey) (*apisv1.CreateServiceKeyResponse, error) {
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	return s.addKeyAs(ctx, id, key)
}

// addKeyAs adds key with id and a new secret; ErrRecordExist if id is taken.
func (s *serviceKeyServiceImpl) addKeyAs(ctx context.Context, id string, key *model.ServiceKey) (*apisv1.CreateServiceKeyResponse, error) {
	// The secret is random enough that a fast hash can't be brute-forced.
	secret, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	key.ID, key.Hash = id, hashSecret(secret)
	if err := s.Store.Add(ctx, key); err != nil {
		return nil, err
	}
	klog.Infof("service key %s (%s, scope %s) created by %s", key.ID, key.Name, key.Scope, key.Creator)
	return &apisv1.CreateServiceKeyResponse{ServiceKeyBase: serviceKeyBase(key, model.LastUse{}), Key: ServiceKeyPrefix + id + "_" + secret}, nil
}

// serviceKeyBase is key as the API shows it, with its last use.
func serviceKeyBase(key *model.ServiceKey, use model.LastUse) apisv1.ServiceKeyBase {
	return apisv1.ServiceKeyBase{
		ID:           key.ID,
		Name:         key.Name,
		Scope:        key.Scope,
		Creator:      key.Creator,
		Account:      key.Account,
		CreateTime:   key.CreateTime,
		ExpiresAt:    key.ExpiresAt,
		LastUsedAt:   use.At,
		LastUsedFrom: use.By,
		AllowedFrom:  key.AllowedFrom,
		Permissions:  key.Permissions,
		Rules:        dtoRules(key.Rules),
		HubLabels:    key.HubLabels,
	}
}

// allowedNetworks is each network as a CIDR, a bare address being one host.
func allowedNetworks(in []string) ([]string, error) {
	var out []string
	for _, n := range in {
		n = strings.TrimSpace(n)
		if ip := net.ParseIP(n); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			n = fmt.Sprintf("%s/%d", ip.String(), bits)
		}
		_, ipnet, err := net.ParseCIDR(n)
		if err != nil {
			return nil, bcode.ErrServiceKeyAllowedFrom
		}
		out = append(out, ipnet.String())
	}
	return out, nil
}

// allowsFrom is whether a key limited to networks may be used from address from.
func allowsFrom(networks []string, from string) bool {
	if len(networks) == 0 {
		return true
	}
	ip := net.ParseIP(from)
	if ip == nil {
		return false
	}
	for _, n := range networks {
		if _, ipnet, err := net.ParseCIDR(n); err == nil && ipnet.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *serviceKeyServiceImpl) GetServiceKey(ctx context.Context, id string) (*apisv1.ServiceKeyBase, error) {
	key := &model.ServiceKey{ID: id}
	if err := s.Store.Get(ctx, key); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrServiceKeyNotFound
		}
		return nil, err
	}
	base := serviceKeyBase(key, lastUse(ctx, s.Store, model.LastUseServiceKey, key.ID))
	return &base, nil
}

// successorLifetime is how long a key rotated from old lives: as long as old
// was made to, and no longer than a key may live now.
func (s *serviceKeyServiceImpl) successorLifetime(old *model.ServiceKey) time.Duration {
	longest := s.lifetime()
	if old.CreateTime.IsZero() || old.ExpiresAt.IsZero() {
		return longest
	}
	if life := old.ExpiresAt.Sub(old.CreateTime); life > 0 && life < longest {
		return life
	}
	return longest
}

func (s *serviceKeyServiceImpl) RotateServiceKey(ctx context.Context, id string) (*apisv1.CreateServiceKeyResponse, error) {
	old := &model.ServiceKey{ID: id}
	if err := s.Store.Get(ctx, old); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrServiceKeyNotFound
		}
		return nil, err
	}
	if old.RotatedTo != "" {
		return nil, bcode.ErrServiceKeyRotated
	}
	if err := s.checkKeysOn(ctx, old.Scope); err != nil {
		return nil, err
	}
	if err := s.checkHolder(ctx, old); err != nil {
		return nil, err
	}
	// The successor's ID is the old key's, hashed, so of rotations on every
	// replica at once, the store lets one add it.
	created, err := s.addKeyAs(ctx, successorID(old.ID), &model.ServiceKey{
		Name: old.Name, Scope: old.Scope, Creator: old.Creator, Account: old.Account,
		ExpiresAt: time.Now().Add(s.successorLifetime(old)), AllowedFrom: old.AllowedFrom,
		Permissions: old.Permissions, Rules: old.Rules, HubLabels: old.HubLabels,
	})
	if errors.Is(err, datastore.ErrRecordExist) {
		return nil, bcode.ErrServiceKeyRotated
	}
	if err != nil {
		return nil, err
	}
	old.RotatedTo = created.ID
	if end := time.Now().Add(serviceKeyRotationOverlap); old.ExpiresAt.IsZero() || old.ExpiresAt.After(end) {
		old.ExpiresAt = end
	}
	if err := s.Store.Put(ctx, old); err != nil {
		return nil, err
	}
	klog.Infof("service key %s rotated to %s", old.ID, created.ID)
	return created, nil
}

func (s *serviceKeyServiceImpl) ListServiceKeys(ctx context.Context) (*apisv1.ListServiceKeysResponse, error) {
	entities, err := s.Store.List(ctx, &model.ServiceKey{}, &datastore.ListOptions{SortBy: []datastore.SortOption{{Key: "createTime", Order: datastore.SortOrderDescending}}})
	if err != nil {
		return nil, err
	}
	resp := &apisv1.ListServiceKeysResponse{Keys: []apisv1.ServiceKeyBase{}, MaxLifetimeHours: int(s.lifetime() / time.Hour)}
	uses := lastUses(ctx, s.Store, model.LastUseServiceKey)
	for _, e := range entities {
		key := e.(*model.ServiceKey)
		resp.Keys = append(resp.Keys, serviceKeyBase(key, uses[key.ID]))
	}
	return resp, nil
}

func (s *serviceKeyServiceImpl) DeleteServiceKey(ctx context.Context, id string) error {
	if err := s.Store.Delete(ctx, &model.ServiceKey{ID: id}); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrServiceKeyNotFound
		}
		return err
	}
	forgetUse(ctx, s.Store, model.LastUseServiceKey, id)
	klog.Infof("service key %s revoked", id)
	return nil
}

func (s *serviceKeyServiceImpl) VerifyServiceKey(ctx context.Context, token, from string) (*model.ServiceKey, error) {
	id, secret, ok := strings.Cut(strings.TrimPrefix(token, ServiceKeyPrefix), "_")
	if !strings.HasPrefix(token, ServiceKeyPrefix) || !ok || id == "" || secret == "" {
		return nil, bcode.ErrServiceKeyInvalid
	}
	key := &model.ServiceKey{ID: id}
	if err := s.Store.Get(ctx, key); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrServiceKeyInvalid
		}
		return nil, err
	}
	// The datastore finds records case-blind; an id is exact.
	if key.ID != id {
		return nil, bcode.ErrServiceKeyInvalid
	}
	if subtle.ConstantTimeCompare([]byte(hashSecret(secret)), []byte(key.Hash)) != 1 {
		return nil, bcode.ErrServiceKeyInvalid
	}
	if !knownScope(key.Scope) {
		return nil, bcode.ErrServiceKeyInvalid
	}
	if err := s.checkKeysOn(ctx, key.Scope); err != nil {
		return nil, err
	}
	if err := s.checkHolder(ctx, key); err != nil {
		return nil, err
	}
	if !allowsFrom(key.AllowedFrom, from) {
		klog.Warningf("service key %s refused: used from %q, outside the networks it is limited to", key.ID, from)
		return nil, bcode.ErrServiceKeyInvalid
	}
	now := time.Now()
	if !key.ExpiresAt.IsZero() && now.After(key.ExpiresAt) {
		return nil, bcode.ErrServiceKeyInvalid
	}
	recordUse(ctx, s.Store, model.LastUseServiceKey, key.ID, from, serviceKeyUseInterval)
	return key, nil
}
