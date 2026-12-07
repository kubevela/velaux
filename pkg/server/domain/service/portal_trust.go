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
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc"
	jose "gopkg.in/go-jose/go-jose.v2"
	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const (
	// portalIssuer is the issuer of the tokens a portal signs for its local users.
	portalIssuer = "velaux-portal"
	// portalIdentityLifetime is the longest a portal-signed token lives.
	portalIdentityLifetime = 5 * time.Minute
	// portalTrustCacheFor is how long a hub reuses its trust setting.
	portalTrustCacheFor = 10 * time.Second
)

// PortalTrustService is how a hub tells who a portal is calling for.
type PortalTrustService interface {
	GetPortalTrust(ctx context.Context) (*apisv1.PortalTrust, error)
	UpdatePortalTrust(ctx context.Context, req apisv1.PortalTrust) (*apisv1.PortalTrust, error)
	// Identify is the hub user an identity token proves, for a call made
	// with service key keyID, and the portal ceiling the call is held to.
	// A new user is made, with no roles.
	Identify(ctx context.Context, token, keyID string) (*model.User, string, error)
	// KeyLimit is the permission sets a portal-signed limit token holds a
	// call to, for a call made with service key keyID; each must be held here.
	KeyLimit(ctx context.Context, token, keyID string) ([]string, []model.PermissionRule, error)
	// TakeGroups gives user the SCIM groups a portal-signed groups token
	// names, for a call made with service key keyID, and the platform roles
	// they grant as far as the hub takes roles on the portal's word. A hub
	// without the portal's key takes none.
	TakeGroups(ctx context.Context, user *model.User, token, keyID string) error
	// AllowsNames is whether a portal may name a user without proving who.
	AllowsNames(ctx context.Context) bool
	// JoinPortal adds this hub to a portal with a join token, once.
	JoinPortal(ctx context.Context, cfg JoinConfig) error
}

type portalTrustServiceImpl struct {
	Store datastore.DataStore `inject:"datastore"`
	// ServiceKeys makes the key a hub gives the portal it joins.
	ServiceKeys ServiceKeyService `inject:""`
	// GroupMapping is this hub's mapping of login provider groups to roles.
	GroupMapping GroupMappingService `inject:""`
	// installConnectors are the sign-in connectors the install names; empty
	// leaves them to the hub's settings.
	installConnectors []string
	// installGroups are the required groups the install names; empty leaves
	// them to the hub's settings.
	installGroups []string

	mu        sync.Mutex
	cached    *model.PortalTrust
	cachedAt  time.Time
	providers map[string]*oidc.Provider
	// providerAt is when each provider's keys were last read afresh.
	providerAt map[string]time.Time
	// groupsSynced is when each SSO or portal groups token, by hash, last had
	// its groups applied, so a token's groups are applied once rather than on
	// every call.
	groupsSynced map[string]time.Time
	// now is the clock; nil is the real one.
	now func() time.Time
}

func (p *portalTrustServiceImpl) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// NewPortalTrustService is a hub's trust in its portal.
func NewPortalTrustService(installConnectors, installGroups []string) PortalTrustService {
	return &portalTrustServiceImpl{installConnectors: installConnectors, installGroups: installGroups}
}

// Init sets the connectors and groups the install names, at every start.
func (p *portalTrustServiceImpl) Init(ctx context.Context) error {
	if len(p.installConnectors) == 0 && len(p.installGroups) == 0 {
		return nil
	}
	t := model.NewPortalTrust()
	exists := p.Store.Get(ctx, t) == nil
	if len(p.installConnectors) > 0 {
		t.AllowedConnectors = p.installConnectors
	}
	if len(p.installGroups) > 0 {
		t.RequiredGroups = p.installGroups
	}
	var err error
	if exists {
		err = p.Store.Put(ctx, t)
	} else {
		err = p.Store.Add(ctx, t)
	}
	p.mu.Lock()
	p.cached = nil
	p.mu.Unlock()
	return err
}

func (p *portalTrustServiceImpl) trust(ctx context.Context) (*model.PortalTrust, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cached != nil && time.Since(p.cachedAt) < portalTrustCacheFor {
		return p.cached, nil
	}
	t := model.NewPortalTrust()
	if err := p.Store.Get(ctx, t); err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
		return nil, err
	}
	p.cached, p.cachedAt = t, time.Now()
	return t, nil
}

func (p *portalTrustServiceImpl) GetPortalTrust(ctx context.Context) (*apisv1.PortalTrust, error) {
	t, err := p.trust(ctx)
	if err != nil {
		return nil, err
	}
	out := &apisv1.PortalTrust{Issuer: t.Issuer, Audience: t.Audience, PortalKey: t.PortalKey, AllowNames: t.AllowNames, PortalRoles: t.PortalRoles, PortalProjectRoles: t.PortalProjectRoles, JobAccounts: t.JobAccounts,
		AllowedConnectors: t.AllowedConnectors, ConnectorsSetByInstall: len(p.installConnectors) > 0,
		RequiredGroups: t.RequiredGroups, GroupsSetByInstall: len(p.installGroups) > 0}
	for _, j := range t.JobIssuers {
		out.JobIssuers = append(out.JobIssuers, apisv1.JobIssuer{Issuer: j.Issuer, Audience: j.Audience})
	}
	return out, nil
}

func (p *portalTrustServiceImpl) UpdatePortalTrust(ctx context.Context, req apisv1.PortalTrust) (*apisv1.PortalTrust, error) {
	if req.Issuer != "" && (!issuerURL(req.Issuer) || req.Audience == "") {
		return nil, bcode.ErrPortalTrustInvalid
	}
	if req.PortalKey != "" {
		if _, err := portalPublicKey(req.PortalKey); err != nil {
			return nil, bcode.ErrPortalTrustInvalid
		}
	}
	for _, level := range []string{req.PortalRoles, req.PortalProjectRoles} {
		switch level {
		case "", model.PortalRolesView, model.PortalRolesAll:
		default:
			return nil, bcode.ErrPortalTrustInvalid
		}
	}
	var issuers []model.JobIssuer
	for _, j := range req.JobIssuers {
		if !issuerURL(j.Issuer) || j.Audience == "" {
			return nil, bcode.ErrPortalTrustInvalid
		}
		issuers = append(issuers, model.JobIssuer{Issuer: j.Issuer, Audience: j.Audience})
	}
	// An account this hub does not have yet is made below, once every check passes.
	var toMake []string
	for _, name := range req.JobAccounts {
		u := &model.User{Name: name}
		err := p.Store.Get(ctx, u)
		switch {
		case errors.Is(err, datastore.ErrRecordNotExist) && validUserName(name):
			toMake = append(toMake, name)
		case err != nil || !u.Service:
			return nil, bcode.ErrPortalTrustInvalid
		}
	}
	for _, c := range append(slices.Clone(req.AllowedConnectors), req.RequiredGroups...) {
		if strings.TrimSpace(c) == "" {
			return nil, bcode.ErrPortalTrustInvalid
		}
	}
	if (len(p.installConnectors) > 0 && !slices.Equal(req.AllowedConnectors, p.installConnectors)) ||
		(len(p.installGroups) > 0 && !slices.Equal(req.RequiredGroups, p.installGroups)) {
		return nil, bcode.ErrPortalTrustSetByInstall
	}
	for _, name := range toMake {
		if _, err := p.portalServiceAccount(ctx, name); err != nil {
			return nil, err
		}
	}
	t := model.NewPortalTrust()
	exists := p.Store.Get(ctx, t) == nil
	// JoinedPortal is kept: what is trusted changes, which portal was joined does not.
	t.Issuer, t.Audience, t.PortalKey, t.AllowNames, t.PortalRoles, t.PortalProjectRoles = req.Issuer, req.Audience, req.PortalKey, req.AllowNames, req.PortalRoles, req.PortalProjectRoles
	t.JobIssuers, t.JobAccounts, t.AllowedConnectors, t.RequiredGroups = issuers, req.JobAccounts, req.AllowedConnectors, req.RequiredGroups
	var err error
	if exists {
		err = p.Store.Put(ctx, t)
	} else {
		err = p.Store.Add(ctx, t)
	}
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.cached = nil
	p.mu.Unlock()
	klog.Infof("portal trust set: issuer %q, audience %q, portal key set %t, names allowed %t, platform roles on the portal's word %q, project roles %q, job issuers %v, job accounts %v, connectors %v, required groups %v", t.Issuer, t.Audience, t.PortalKey != "", t.AllowNames, t.PortalRoles, t.PortalProjectRoles, t.JobIssuers, t.JobAccounts, t.AllowedConnectors, t.RequiredGroups)
	return &req, nil
}

// issuerURL is whether raw can be an issuer: https, or http on this machine.
func issuerURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (u.Scheme == schemeHTTPS || (u.Scheme == schemeHTTP && isLoopback(u.Hostname())))
}

func (p *portalTrustServiceImpl) AllowsNames(ctx context.Context) bool {
	t, err := p.trust(ctx)
	return err == nil && t.AllowNames
}

func portalPublicKey(b64 string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("not a base64 Ed25519 public key")
	}
	return ed25519.PublicKey(raw), nil
}

// identityClaims are the claims a hub reads from either kind of token.
type identityClaims struct {
	Issuer   string          `json:"iss"`
	Audience json.RawMessage `json:"aud"`
	Subject  string          `json:"sub"`
	Email    string          `json:"email"`
	// Groups are the login provider's groups for the user, on its own tokens.
	Groups []string `json:"groups,omitempty"`
	// Use marks a portal-signed token that is not an identity.
	Use string `json:"use,omitempty"`
	// Service is a portal-signed token for one of the portal's service
	// accounts, named by Subject, rather than for a person.
	Service bool `json:"svc,omitempty"`
	// Job is, on a service account's token, the base64url SHA-256 of the CI
	// job token the portal signed the job in with, sent beside it.
	Job           string `json:"job,omitempty"`
	EmailVerified *bool  `json:"email_verified"`
	IssuedAt      int64  `json:"iat"`
	Expiry        int64  `json:"exp"`
}

// unverifiedIssuer is the issuer a token claims, to pick how to verify it.
func unverifiedIssuer(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var c identityClaims
	if json.Unmarshal(body, &c) != nil {
		return ""
	}
	return c.Issuer
}

func (p *portalTrustServiceImpl) Identify(ctx context.Context, token, keyID string) (*model.User, string, error) {
	t, err := p.trust(ctx)
	if err != nil {
		return nil, "", err
	}
	switch iss := unverifiedIssuer(token); {
	case t.Issuer != "" && iss == t.Issuer:
		claims, err := p.verifyLogin(ctx, t, token)
		if err != nil {
			klog.Warningf("identity token from %s refused: %s", iss, err.Error())
			return nil, "", bcode.ErrIdentityInvalid
		}
		if connector := dexConnector(claims.Subject); !takesConnector(t, connector) {
			klog.Warningf("identity token for %s refused: signed in through %q, not one of %v", claims.Email, connector, t.AllowedConnectors)
			return nil, "", bcode.ErrIdentityConnector
		}
		if !inRequiredGroups(t, claims.Groups) {
			klog.Warningf("identity token for %s refused: in none of the required groups %v", claims.Email, t.RequiredGroups)
			return nil, "", bcode.ErrIdentityGroups
		}
		user, err := p.userByEmail(ctx, claims.Email)
		if err != nil {
			return nil, "", err
		}
		if err := p.applyGroups(ctx, t, user, token, claims.Groups); err != nil {
			return nil, "", err
		}
		return user, "", nil
	case t.PortalKey != "" && iss == portalIssuer:
		c, err := verifyPortalIdentity(t.PortalKey, token, keyID, time.Now())
		if err != nil {
			klog.Warningf("portal-signed identity refused: %s", err.Error())
			return nil, "", bcode.ErrIdentityInvalid
		}
		if c.Job != "" {
			user, taken, err := p.jobAccount(ctx, t, c)
			if taken || err != nil {
				return user, "", err
			}
		}
		if !c.Service && !takesConnector(t, dexPasswordConnector) {
			klog.Warningf("portal-signed identity for %s refused: the portal's own users are not among %v", c.Email, t.AllowedConnectors)
			return nil, "", bcode.ErrIdentityConnector
		}
		if !c.Service && !inRequiredGroups(t, nil) {
			klog.Warningf("portal-signed identity for %s refused: it carries no groups, and this hub requires one of %v", c.Email, t.RequiredGroups)
			return nil, "", bcode.ErrIdentityGroups
		}
		var user *model.User
		if c.Service {
			user, err = p.portalServiceAccount(ctx, c.Subject)
		} else {
			user, err = p.userByEmail(ctx, c.Email)
		}
		if err != nil {
			return nil, "", err
		}
		// A hub's platform roles are taken on the portal's word alone only as
		// far as the hub allows: a taken-over portal could sign for anyone.
		ceiling := p.ceiling(ctx, t.PortalRoles, user.UserRoles)
		if ceiling != "" {
			klog.Infof("portal-signed identity for %q held to %s: platform roles %v, portal roles %q", user.Name, ceiling, user.UserRoles, t.PortalRoles)
		} else if len(user.UserRoles) > 0 {
			klog.Infof("portal-signed identity for %q taken with platform roles %v (portal roles: %s)", user.Name, user.UserRoles, t.PortalRoles)
		}
		return user, ceiling, nil
	}
	klog.Warningf("identity token refused: %s", untrustedIssuer(t, unverifiedIssuer(token)))
	return nil, "", bcode.ErrIdentityInvalid
}

// untrustedIssuer says why a token's issuer is none the hub takes, naming the
// issuers it does.
func untrustedIssuer(t *model.PortalTrust, iss string) string {
	var trusted []string
	if t.Issuer != "" {
		trusted = append(trusted, t.Issuer)
	}
	if t.PortalKey != "" {
		trusted = append(trusted, portalIssuer+" (portal-signed)")
	}
	if len(trusted) == 0 {
		trusted = []string{"none"}
	}
	if iss == "" {
		return fmt.Sprintf("it names no issuer; this hub trusts %s", strings.Join(trusted, ", "))
	}
	return fmt.Sprintf("issued by %s; this hub trusts %s", iss, strings.Join(trusted, ", "))
}

// jobAccount is the hub's own service account a CI job acts as, where the
// hub pins the job token's issuer: the provider proves the job, the portal
// only which account its rules map it to. taken is false where the hub pins
// no such issuer, for the call to go on as any portal service account's.
func (p *portalTrustServiceImpl) jobAccount(ctx context.Context, t *model.PortalTrust, c *identityClaims) (user *model.User, taken bool, err error) {
	job := JobTokenFrom(ctx)
	if !c.Service || job == "" || jobHash(job) != c.Job {
		klog.Warningf("portal-signed job identity for %q refused: the job token is missing or another", c.Subject)
		return nil, true, bcode.ErrIdentityInvalid
	}
	iss := unverifiedIssuer(job)
	var pinned *model.JobIssuer
	for i := range t.JobIssuers {
		if t.JobIssuers[i].Issuer == iss {
			pinned = &t.JobIssuers[i]
		}
	}
	if pinned == nil {
		return nil, false, nil
	}
	provider, err := p.provider(ctx, pinned.Issuer)
	if err != nil {
		return nil, true, err
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: pinned.Audience, SupportedSigningAlgs: tokenSigningAlgs}).Verify(ctx, job)
	if err != nil {
		klog.Warningf("job token from %s refused: %s", iss, err.Error())
		return nil, true, bcode.ErrIdentityInvalid
	}
	user = &model.User{Name: c.Subject}
	if !slices.Contains(t.JobAccounts, c.Subject) || p.Store.Get(ctx, user) != nil || !user.Service {
		klog.Warningf("job %q from %s refused: the portal maps it to %q, which this hub does not allow", idToken.Subject, iss, c.Subject)
		return nil, true, bcode.ErrIdentityJobAccount
	}
	klog.Infof("job %q from %s acts as %q, as the portal maps it", idToken.Subject, iss, c.Subject)
	return user, true, nil
}

// jobHash is how a portal-signed note names the job token it goes with.
func jobHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ceiling is what level holds roles to on the portal's word, or "" where
// they are taken whole.
func (p *portalTrustServiceImpl) ceiling(ctx context.Context, level string, roles []string) string {
	switch {
	case len(roles) == 0 || p.takesRoles(ctx, level, roles):
		return ""
	case level == model.PortalRolesView:
		return PortalCeilingView
	}
	return PortalCeilingProject
}

// takesRoles is whether level lets the hub take roles on the portal's word.
// At PortalRolesView, each allowing permission of each role must only list
// or view resources in portalViewable; a denying one never adds power.
func (p *portalTrustServiceImpl) takesRoles(ctx context.Context, level string, roles []string) bool {
	switch level {
	case model.PortalRolesAll:
		return true
	case model.PortalRolesView:
	default:
		return false
	}
	for _, name := range roles {
		role := &model.Role{Name: name}
		if err := p.Store.Get(ctx, role); err != nil {
			return false
		}
		for _, pn := range role.Permissions {
			perm := &model.Permission{Name: pn}
			if err := p.Store.Get(ctx, perm); err != nil {
				return false
			}
			if perm.Effect == permissionDeny {
				continue
			}
			if !viewOnly(perm) {
				return false
			}
		}
	}
	return true
}

// takesProjectRole is whether the hub gives project's role on the portal's
// word at level. At PortalRolesView, each allowing permission of the role
// must only list or view.
func (p *portalTrustServiceImpl) takesProjectRole(ctx context.Context, level, project, name string) bool {
	switch level {
	case model.PortalRolesAll:
		return true
	case model.PortalRolesView:
	default:
		return false
	}
	role := &model.Role{Name: name, Project: project}
	if err := p.Store.Get(ctx, role); err != nil {
		return false
	}
	for _, pn := range role.Permissions {
		perm := &model.Permission{Name: pn, Project: project}
		if err := p.Store.Get(ctx, perm); err != nil {
			return false
		}
		if perm.Effect != permissionDeny && !viewActions(perm.Actions) {
			return false
		}
	}
	return true
}

// syncGroups gives user the platform and project roles their groups grant:
// in full where a group the IdP signed grants one, and otherwise only as far
// as t takes the portal's word.
func (p *portalTrustServiceImpl) syncGroups(ctx context.Context, t *model.PortalTrust, user *model.User) (changed bool, err error) {
	before := slices.Clone(user.UserRoles)
	granted, mapped, err := p.GroupMapping.PlatformRolesFor(ctx, user.Groups)
	if err != nil {
		return false, err
	}
	if mapped {
		signedIn, _, err := p.GroupMapping.PlatformRolesFor(ctx, user.SignInGroups)
		if err != nil {
			return false, err
		}
		granted = slices.DeleteFunc(granted, func(r string) bool {
			if slices.Contains(signedIn, r) || p.takesRoles(ctx, t.PortalRoles, []string{r}) {
				return false
			}
			klog.Infof("user %q not given platform role %s: only portal groups grant it, and portal roles are %q", user.Name, r, t.PortalRoles)
			return true
		})
		syncGroupPlatformRoles(user, granted)
	}
	return mapped && !slices.Equal(before, user.UserRoles), nil
}

// syncProjectGroups gives user the project roles their groups grant, as syncGroups does platform roles.
func (p *portalTrustServiceImpl) syncProjectGroups(ctx context.Context, t *model.PortalTrust, user *model.User) {
	takes := func(project, role string) bool { return p.takesProjectRole(ctx, t.PortalProjectRoles, project, role) }
	if err := p.GroupMapping.SyncPortalUserGroupMappings(ctx, user.Name, user.Groups, user.SignInGroups, takes); err != nil {
		klog.Errorf("failed to sync group mappings for user %s: %s", user.Name, err.Error())
	}
}

// verifyLogin is the verified email in an ID token from the trusted provider.
func (p *portalTrustServiceImpl) verifyLogin(ctx context.Context, t *model.PortalTrust, token string) (*identityClaims, error) {
	provider, err := p.provider(ctx, t.Issuer)
	if err != nil {
		return nil, err
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: t.Audience}).Verify(ctx, token)
	if err != nil && strings.Contains(err.Error(), "signature") && p.forgetProvider(t.Issuer) {
		if provider, err = p.provider(ctx, t.Issuer); err != nil {
			return nil, err
		}
		idToken, err = provider.Verifier(&oidc.Config{ClientID: t.Audience}).Verify(ctx, token)
	}
	if err != nil {
		return nil, err
	}
	var c identityClaims
	if err := idToken.Claims(&c); err != nil {
		return nil, err
	}
	if c.Email == "" || c.EmailVerified == nil || !*c.EmailVerified {
		return nil, errors.New("the token carries no verified email")
	}
	return &c, nil
}

// applyGroups keeps user's login provider groups and gives them the roles
// this hub maps those groups to, as a sign-in on the hub would, once for each
// token.
func (p *portalTrustServiceImpl) applyGroups(ctx context.Context, t *model.PortalTrust, user *model.User, token string, groups []string) error {
	if p.GroupMapping == nil {
		return nil
	}
	sum := sha256.Sum256([]byte(token))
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
	if err := p.syncTokenGroups(ctx, t, user, groups); err != nil {
		// Not synced after all, so the token's next call tries again.
		p.mu.Lock()
		delete(p.groupsSynced, key)
		p.mu.Unlock()
		return err
	}
	return nil
}

// syncTokenGroups keeps groups as user's sign-in groups, with the roles they
// map to, and their project roles.
func (p *portalTrustServiceImpl) syncTokenGroups(ctx context.Context, t *model.PortalTrust, user *model.User, groups []string) error {
	before := user.Groups
	user.SetSignInGroups(groups)
	changed, err := p.syncGroups(ctx, t, user)
	if err != nil {
		return err
	}
	if changed || !slices.Equal(before, user.Groups) {
		if err := p.Store.Put(ctx, user); err != nil {
			return err
		}
	}
	p.syncProjectGroups(ctx, t, user)
	return nil
}

// takesConnector is whether the hub takes users who signed in to the portal
// through connector.
func takesConnector(t *model.PortalTrust, connector string) bool {
	return len(t.AllowedConnectors) == 0 || slices.Contains(t.AllowedConnectors, connector)
}

// inRequiredGroups is whether someone in groups is in one of the groups the
// hub requires of people the portal signs in.
func inRequiredGroups(t *model.PortalTrust, groups []string) bool {
	if len(t.RequiredGroups) == 0 {
		return true
	}
	for _, g := range groups {
		if slices.Contains(t.RequiredGroups, g) {
			return true
		}
	}
	return false
}

// portalTokenGroupsKept is how long a token's groups are remembered as
// applied: longer than any ID token lives.
const portalTokenGroupsKept = 2 * time.Hour

// providerReread is how long a provider's keys are kept before a token signed
// with a key not among them has them read again. The provider says to keep
// them until it next changes keys, which a restored or replaced provider
// does early.
const providerReread = time.Minute

// forgetProvider drops what is known of issuer's keys, unless they were read
// within providerReread, saying whether it did.
func (p *portalTrustServiceImpl) forgetProvider(issuer string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.clock().Sub(p.providerAt[issuer]) < providerReread {
		return false
	}
	delete(p.providers, issuer)
	return true
}

func (p *portalTrustServiceImpl) provider(ctx context.Context, issuer string) (*oidc.Provider, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if pr, ok := p.providers[issuer]; ok {
		return pr, nil
	}
	pr, err := oidc.NewProvider(context.WithoutCancel(ctx), issuer)
	if err != nil {
		return nil, err
	}
	if p.providers == nil {
		p.providers = map[string]*oidc.Provider{}
	}
	p.providers[issuer] = pr
	if p.providerAt == nil {
		p.providerAt = map[string]time.Time{}
	}
	p.providerAt[issuer] = p.clock()
	return pr, nil
}

// portalClaims is claims with the issuer, audience, issue time and expiry of
// a token a portal signs for keyID, lasting lifetime from now.
func portalClaims(keyID string, now time.Time, lifetime time.Duration, claims map[string]interface{}) map[string]interface{} {
	claims["iss"] = portalIssuer
	claims["aud"] = keyID
	claims["iat"] = now.Unix()
	claims["exp"] = now.Add(lifetime).Unix()
	return claims
}

// signPortalIdentity is a token a portal signs for one of its own users,
// for one hub's key, lasting lifetime from now.
func signPortalIdentity(key ed25519.PrivateKey, keyID, user, email string, now time.Time, lifetime time.Duration) (string, error) {
	return signPortalClaims(key, portalClaims(keyID, now, lifetime, map[string]interface{}{
		"sub": user, "email": email,
	}))
}

// signPortalServiceAccount is a token a portal signs for one of its service
// accounts, for one hub's key, lasting lifetime from now.
func signPortalServiceAccount(key ed25519.PrivateKey, keyID, account string, now time.Time, lifetime time.Duration) (string, error) {
	return signPortalClaims(key, portalClaims(keyID, now, lifetime, map[string]interface{}{
		"sub": account, "svc": true,
	}))
}

// signPortalJob is a token a portal signs for one of its service accounts
// that a CI job signed in as, for one hub's key, naming the job's token.
func signPortalJob(key ed25519.PrivateKey, keyID, account, jobToken string, now time.Time, lifetime time.Duration) (string, error) {
	return signPortalClaims(key, portalClaims(keyID, now, lifetime, map[string]interface{}{
		"sub": account, "svc": true, "job": jobHash(jobToken),
	}))
}

// portalLimitUse marks a token as a limit, never an identity.
const portalLimitUse = "limit"

// signPortalLimit is a token a portal signs for one hub's key, naming the
// permission sets and own rules a call made with a key or CI token is held
// to. It names no one, so no hub takes it as an identity.
func signPortalLimit(key ed25519.PrivateKey, keyID string, sets []string, rules []model.PermissionRule, now time.Time, lifetime time.Duration) (string, error) {
	return signPortalClaims(key, portalClaims(keyID, now, lifetime, map[string]interface{}{
		"use": portalLimitUse, "sets": sets, "rules": rules,
	}))
}

// limitClaims are the claims of a portal's limit token.
type limitClaims struct {
	Issuer   string                 `json:"iss"`
	Audience json.RawMessage        `json:"aud"`
	Use      string                 `json:"use"`
	Sets     []string               `json:"sets"`
	Rules    []model.PermissionRule `json:"rules"`
	IssuedAt int64                  `json:"iat"`
	Expiry   int64                  `json:"exp"`
}

// verifyPortalLimit is the sets and rules a limit token signed by portalKey,
// for keyID and still current, names.
func verifyPortalLimit(portalKey, token, keyID string, now time.Time) (*limitClaims, error) {
	var c limitClaims
	if err := verifyPortalSigned(portalKey, token, &c); err != nil {
		return nil, err
	}
	var aud string
	switch {
	case c.Issuer != portalIssuer || c.Use != portalLimitUse || len(c.Sets)+len(c.Rules) == 0:
		return nil, errors.New("not a limit")
	case json.Unmarshal(c.Audience, &aud) != nil || aud != keyID:
		return nil, errors.New("made for another key")
	case c.Expiry-c.IssuedAt > int64(portalIdentityLifetime/time.Second):
		return nil, errors.New("made to last too long")
	case now.Unix() >= c.Expiry || now.Unix() < c.IssuedAt-60:
		return nil, errors.New("ended, or not begun")
	}
	return &c, nil
}

func (p *portalTrustServiceImpl) KeyLimit(ctx context.Context, token, keyID string) ([]string, []model.PermissionRule, error) {
	t, err := p.trust(ctx)
	if err != nil {
		return nil, nil, err
	}
	c, err := verifyPortalLimit(t.PortalKey, token, keyID, time.Now())
	if err != nil {
		klog.Warningf("portal-signed limit refused: %s", err.Error())
		return nil, nil, bcode.ErrIdentityInvalid
	}
	for _, name := range c.Sets {
		if err := permissionSetExists(ctx, p.Store, name); err != nil {
			if errors.Is(err, bcode.ErrPermissionSetNotFound) {
				klog.Warningf("a portal key's call names permission set %q, which this hub does not hold", name)
				return nil, nil, bcode.ErrKeySetMissing
			}
			return nil, nil, err
		}
	}
	return c.Sets, c.Rules, nil
}

// verifyPortalSigned decodes into claims a token portalKey signed.
func verifyPortalSigned(portalKey, token string, claims interface{}) error {
	pub, err := portalPublicKey(portalKey)
	if err != nil {
		return err
	}
	jws, err := jose.ParseSigned(token)
	if err != nil {
		return err
	}
	// One spelling per token: the parser drops whitespace and the unused
	// low bits of a final base64 character.
	if again, err := jws.CompactSerialize(); err != nil || again != token {
		return errors.New("not a token in its compact form")
	}
	if len(jws.Signatures) != 1 || jws.Signatures[0].Header.Algorithm != string(jose.EdDSA) {
		return errors.New("not an EdDSA token")
	}
	body, err := jws.Verify(pub)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, claims)
}

func signPortalClaims(key ed25519.PrivateKey, claims map[string]interface{}) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: key}, nil)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	jws, err := signer.Sign(body)
	if err != nil {
		return "", err
	}
	return jws.CompactSerialize()
}

// verifyPortalIdentity is the claims of a portal-signed token, if the
// portal's key signed it for keyID, it lives no longer than
// portalIdentityLifetime, it has not ended, and it names a person by email or
// a service account by name.
func verifyPortalIdentity(portalKey, token, keyID string, now time.Time) (*identityClaims, error) {
	var c identityClaims
	if err := verifyPortalSigned(portalKey, token, &c); err != nil {
		return nil, err
	}
	if c.Use != "" {
		return nil, errors.New("not an identity")
	}
	var aud string
	if json.Unmarshal(c.Audience, &aud) != nil || aud != keyID {
		return nil, errors.New("made for another key")
	}
	if c.Expiry-c.IssuedAt > int64(portalIdentityLifetime/time.Second) {
		return nil, errors.New("made to last too long")
	}
	if now.Unix() >= c.Expiry || now.Unix() < c.IssuedAt-60 {
		return nil, errors.New("ended, or not begun")
	}
	switch {
	case c.Service && (c.Email != "" || !validUserName(c.Subject)):
		return nil, errors.New("not a service account name")
	case !c.Service && c.Email == "":
		return nil, errors.New("no email")
	}
	return &c, nil
}

var userNameChars = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

// validUserName is a name a user may be made with.
func validUserName(name string) bool {
	return len(name) >= 2 && len(name) <= datastore.PrimaryKeyMaxLength && userNameChars.MatchString(name)
}

// portalServiceAccount is this hub's copy of the portal's service account
// name, made with no roles if there is none. A user of that name that is not
// such a copy is never taken for it.
func (p *portalTrustServiceImpl) portalServiceAccount(ctx context.Context, name string) (*model.User, error) {
	user := &model.User{Name: name}
	err := p.Store.Get(ctx, user)
	if errors.Is(err, datastore.ErrRecordNotExist) {
		user = &model.User{Name: name, Service: true, FromPortal: true, UserRoles: []string{}}
		if err = p.Store.Add(ctx, user); err == nil {
			klog.Infof("service account %q created, with no roles, for the portal's account of that name", name)
			return user, nil
		}
		if errors.Is(err, datastore.ErrRecordExist) {
			user = &model.User{Name: name}
			err = p.Store.Get(ctx, user)
		}
	}
	if err != nil {
		return nil, err
	}
	if !user.Service || !user.FromPortal {
		klog.Warningf("portal service account %q refused: this hub has a user of that name of its own", name)
		return nil, bcode.ErrIdentityNameTaken
	}
	return user, nil
}

// portalUserID is the name a hub gives someone the portal sends: "portal-"
// and a hash of their email, keyed with this hub's install id, so it says
// nothing of them yet every call for them works out the same one. long is a
// longer hash, for when the short one is another user's.
func (p *portalTrustServiceImpl) portalUserID(ctx context.Context, email string, long bool) (string, error) {
	info, err := systemInfoServiceImpl{Store: p.Store}.Get(ctx)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, []byte(info.InstallID))
	mac.Write([]byte(strings.ToLower(email)))
	n := 6
	if long {
		n = 12
	}
	return "portal-" + hex.EncodeToString(mac.Sum(nil)[:n]), nil
}

// userByEmail is the hub user with email, made with no roles if there is none,
// and named by portalUserID.
func (p *portalTrustServiceImpl) userByEmail(ctx context.Context, email string) (*model.User, error) {
	found, err := p.Store.List(ctx, &model.User{Email: email}, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	for _, e := range found {
		if u := e.(*model.User); strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	name, err := p.portalUserID(ctx, email, false)
	if err != nil {
		return nil, err
	}
	if taken := (&model.User{Name: name}); p.Store.Get(ctx, taken) == nil {
		if strings.EqualFold(taken.Email, email) {
			return taken, nil
		}
		if name, err = p.portalUserID(ctx, email, true); err != nil {
			return nil, err
		}
	}
	user := &model.User{Name: name, Email: email, UserRoles: []string{}, ViaPortal: true}
	if err := p.Store.Add(ctx, user); err != nil {
		// Calls for one newcomer arrive together; one makes them, the rest
		// find them.
		made := &model.User{Name: name}
		if errors.Is(err, datastore.ErrRecordExist) && p.Store.Get(ctx, made) == nil && strings.EqualFold(made.Email, email) {
			return made, nil
		}
		return nil, err
	}
	klog.Infof("user %q created, with no roles, for %s signed in through the portal", name, email)
	return user, nil
}
