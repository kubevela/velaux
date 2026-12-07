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
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// ScimSecretPrefix starts every SCIM secret, so a leaked one is easy to find.
const ScimSecretPrefix = "vsc_"

// maxLiveScimSecrets is how many SCIM secrets may work at once: the IdP's
// current one and the one it is being moved to.
const maxLiveScimSecrets = 2

// ScimSecretService manages the secrets identity providers provision users with.
type ScimSecretService interface {
	CreateScimSecret(ctx context.Context, creator string, req apisv1.CreateScimSecretRequest) (*apisv1.CreateScimSecretResponse, error)
	ListScimSecrets(ctx context.Context) (*apisv1.ListScimSecretsResponse, error)
	DeleteScimSecret(ctx context.Context, id string) error
	// VerifyScimSecret is the secret a token names, if the token is that
	// secret's and it has not expired. from is the caller's address.
	VerifyScimSecret(ctx context.Context, token, from string) (*model.ScimSecret, error)
}

type scimSecretServiceImpl struct {
	Store datastore.DataStore `inject:"datastore"`
}

// NewScimSecretService is the SCIM secret service.
func NewScimSecretService() ScimSecretService {
	return &scimSecretServiceImpl{}
}

func (s *scimSecretServiceImpl) CreateScimSecret(ctx context.Context, creator string, req apisv1.CreateScimSecretRequest) (*apisv1.CreateScimSecretResponse, error) {
	now := time.Now()
	if !req.ExpiresAt.IsZero() && !req.ExpiresAt.After(now) {
		return nil, bcode.ErrScimSecretExpiry
	}
	behind, err := s.behindPortal(ctx)
	if err != nil {
		return nil, err
	}
	if behind {
		return nil, bcode.ErrScimBehindPortal
	}
	secrets, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	live := 0
	for _, e := range secrets {
		if e.Live(now) {
			live++
		}
	}
	if live >= maxLiveScimSecrets {
		return nil, bcode.ErrScimSecretLimit
	}
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	// The secret is random enough that a fast hash can't be brute-forced.
	secret, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	stored := &model.ScimSecret{ID: id, Hash: hashSecret(secret), Creator: creator, ExpiresAt: req.ExpiresAt}
	if err := s.Store.Add(ctx, stored); err != nil {
		return nil, err
	}
	klog.Infof("SCIM secret %s created by %s", id, creator)
	return &apisv1.CreateScimSecretResponse{ScimSecretBase: scimSecretBase(stored, model.LastUse{}), Secret: ScimSecretPrefix + id + "_" + secret}, nil
}

// behindPortal is whether this VelaUX is a hub that trusts a Global Portal,
// which provisions people for it.
func (s *scimSecretServiceImpl) behindPortal(ctx context.Context) (bool, error) {
	trust := model.NewPortalTrust()
	if err := s.Store.Get(ctx, trust); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return false, nil
		}
		return false, err
	}
	return trust.Issuer != "" || trust.PortalKey != "", nil
}

func (s *scimSecretServiceImpl) list(ctx context.Context) ([]*model.ScimSecret, error) {
	entities, err := s.Store.List(ctx, &model.ScimSecret{}, &datastore.ListOptions{SortBy: []datastore.SortOption{{Key: "createTime", Order: datastore.SortOrderDescending}}})
	if err != nil {
		return nil, err
	}
	out := make([]*model.ScimSecret, 0, len(entities))
	for _, e := range entities {
		out = append(out, e.(*model.ScimSecret))
	}
	return out, nil
}

// scimSecretBase is s as the API shows it, with its last use.
func scimSecretBase(s *model.ScimSecret, use model.LastUse) apisv1.ScimSecretBase {
	return apisv1.ScimSecretBase{ID: s.ID, Creator: s.Creator, CreateTime: s.CreateTime, ExpiresAt: s.ExpiresAt, LastUsedAt: use.At, LastUsedFrom: use.By}
}

func (s *scimSecretServiceImpl) ListScimSecrets(ctx context.Context) (*apisv1.ListScimSecretsResponse, error) {
	secrets, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	behind, err := s.behindPortal(ctx)
	if err != nil {
		return nil, err
	}
	resp := &apisv1.ListScimSecretsResponse{Secrets: []apisv1.ScimSecretBase{}, BehindPortal: behind}
	uses := lastUses(ctx, s.Store, model.LastUseScimSecret)
	for _, e := range secrets {
		resp.Secrets = append(resp.Secrets, scimSecretBase(e, uses[e.ID]))
	}
	return resp, nil
}

func (s *scimSecretServiceImpl) DeleteScimSecret(ctx context.Context, id string) error {
	if err := s.Store.Delete(ctx, &model.ScimSecret{ID: id}); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrScimSecretNotFound
		}
		return err
	}
	forgetUse(ctx, s.Store, model.LastUseScimSecret, id)
	klog.Infof("SCIM secret %s revoked", id)
	return nil
}

func (s *scimSecretServiceImpl) VerifyScimSecret(ctx context.Context, token, from string) (*model.ScimSecret, error) {
	id, secret, ok := strings.Cut(strings.TrimPrefix(token, ScimSecretPrefix), "_")
	if !strings.HasPrefix(token, ScimSecretPrefix) || !ok || id == "" || secret == "" {
		return nil, bcode.ErrScimSecretInvalid
	}
	stored := &model.ScimSecret{ID: id}
	if err := s.Store.Get(ctx, stored); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrScimSecretInvalid
		}
		return nil, err
	}
	// The datastore finds records case-blind; an id is exact.
	if stored.ID != id {
		return nil, bcode.ErrScimSecretInvalid
	}
	if subtle.ConstantTimeCompare([]byte(hashSecret(secret)), []byte(stored.Hash)) != 1 {
		return nil, bcode.ErrScimSecretInvalid
	}
	now := time.Now()
	if !stored.Live(now) {
		return nil, bcode.ErrScimSecretInvalid
	}
	recordUse(ctx, s.Store, model.LastUseScimSecret, stored.ID, from, serviceKeyUseInterval)
	return stored, nil
}
