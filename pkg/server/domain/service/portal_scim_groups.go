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
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// GroupsHeader carries the token a Global Portal signs naming the SCIM
// groups of the user it calls for.
const GroupsHeader = "X-VelaUX-Groups"

// portalGroupsUse marks a token as a user's groups, never an identity.
const portalGroupsUse = "groups"

// signPortalGroups is a token a portal signs for one hub's key, naming the
// SCIM groups of the user with email.
func signPortalGroups(key ed25519.PrivateKey, keyID, email string, groups []string, now time.Time, lifetime time.Duration) (string, error) {
	if groups == nil {
		groups = []string{}
	}
	return signPortalClaims(key, map[string]interface{}{
		"iss": portalIssuer, "aud": keyID, "use": portalGroupsUse, "for": email, "groups": groups,
		"iat": now.Unix(), "exp": now.Add(lifetime).Unix(),
	})
}

// groupsClaims are the claims of a portal's groups token.
type groupsClaims struct {
	Issuer   string          `json:"iss"`
	Audience json.RawMessage `json:"aud"`
	Use      string          `json:"use"`
	// For is the email of the user the groups are of.
	For      string   `json:"for"`
	Groups   []string `json:"groups"`
	IssuedAt int64    `json:"iat"`
	Expiry   int64    `json:"exp"`
}

// verifyPortalGroups is the groups a groups token signed by portalKey, for
// keyID and still current, names.
func verifyPortalGroups(portalKey, token, keyID string, now time.Time) (*groupsClaims, error) {
	var c groupsClaims
	if err := verifyPortalSigned(portalKey, token, &c); err != nil {
		return nil, err
	}
	var aud string
	switch {
	case c.Issuer != portalIssuer || c.Use != portalGroupsUse || c.For == "" || c.Groups == nil:
		return nil, errors.New("not a list of groups")
	case json.Unmarshal(c.Audience, &aud) != nil || aud != keyID:
		return nil, errors.New("made for another key")
	case c.Expiry-c.IssuedAt > int64(portalIdentityLifetime/time.Second):
		return nil, errors.New("made to last too long")
	case now.Unix() >= c.Expiry || now.Unix() < c.IssuedAt-60:
		return nil, errors.New("ended, or not begun")
	}
	return &c, nil
}

func (p *portalIdentityServiceImpl) GroupsFor(ctx context.Context, user, keyID string) (string, error) {
	u := &model.User{Name: user}
	if err := p.Store.Get(ctx, u); err != nil {
		return "", err
	}
	if u.Service || u.Email == "" {
		return "", nil
	}
	cacheKey := "groups\x00" + user + "\x00" + keyID + "\x00" + strings.Join(u.ScimGroups, "\x00")
	return p.signed(ctx, cacheKey, func(key ed25519.PrivateKey) (string, error) {
		return signPortalGroups(key, keyID, u.Email, u.ScimGroups, p.clock(), portalIdentityLifetime)
	})
}

func (p *portalTrustServiceImpl) TakeGroups(ctx context.Context, user *model.User, token, keyID string) error {
	t, err := p.trust(ctx)
	if err != nil {
		return err
	}
	if token == "" || t.PortalKey == "" {
		return nil
	}
	c, err := verifyPortalGroups(t.PortalKey, token, keyID, time.Now())
	if err == nil && !strings.EqualFold(c.For, user.Email) {
		err = errors.New("signed for " + c.For)
	}
	if err != nil {
		klog.Warningf("portal-signed groups for %q refused: %s", user.Name, err.Error())
		return bcode.ErrIdentityInvalid
	}
	sum := sha256.Sum256([]byte("scim\x00" + token + "\x00" + strings.Join(user.SignInGroups, "\x00")))
	key := hex.EncodeToString(sum[:])
	now := p.clock()
	p.mu.Lock()
	_, seen := p.groupsSynced[key]
	if !seen {
		if p.groupsSynced == nil {
			p.groupsSynced = map[string]time.Time{}
		}
		for k, at := range p.groupsSynced {
			if now.Sub(at) > portalTokenGroupsKept {
				delete(p.groupsSynced, k)
			}
		}
		p.groupsSynced[key] = now
	}
	p.mu.Unlock()
	if seen {
		return nil
	}

	before, roles := user.Groups, user.UserRoles
	user.SetScimGroups(c.Groups)
	if p.GroupMapping != nil {
		if _, err := p.syncGroups(ctx, t, user); err != nil {
			return err
		}
	}
	if slices.Equal(before, user.Groups) && slices.Equal(roles, user.UserRoles) {
		return nil
	}
	if err := p.Store.Put(ctx, user); err != nil {
		return err
	}
	if p.GroupMapping != nil {
		p.syncProjectGroups(ctx, t, user)
	}
	return nil
}
