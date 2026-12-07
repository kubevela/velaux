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
	"errors"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc"
	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// MachineAccessService is how machines may sign in to this VelaUX.
type MachineAccessService interface {
	GetMachineAccess(ctx context.Context) (*apisv1.MachineAccess, error)
	UpdateMachineAccess(ctx context.Context, req apisv1.MachineAccess) (*apisv1.MachineAccess, error)
}

type machineAccessServiceImpl struct {
	Store datastore.DataStore `inject:"datastore"`
}

// NewMachineAccessService keeps how machines may sign in.
func NewMachineAccessService() MachineAccessService {
	return &machineAccessServiceImpl{}
}

// machineAccess is the stored setting, or the default (keys allowed, no
// globs) if none was saved.
func machineAccess(ctx context.Context, store datastore.DataStore) (*model.MachineAccess, error) {
	m := model.NewMachineAccess()
	if err := store.Get(ctx, m); err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
		return nil, err
	}
	return m, nil
}

func machineAccessDTO(m *model.MachineAccess) *apisv1.MachineAccess {
	return &apisv1.MachineAccess{PersonalKeysOff: m.PersonalKeysOff, ServiceKeysOff: m.ServiceKeysOff, Globs: m.Globs, ReadOnlyUsers: m.ReadOnlyUsers, ReadOnlyGroups: m.ReadOnlyGroups}
}

// trimmedNames is each of in trimmed, without blanks or repeats, in order.
func trimmedNames(in []string) []string {
	var out []string
	for _, n := range in {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (m *machineAccessServiceImpl) GetMachineAccess(ctx context.Context) (*apisv1.MachineAccess, error) {
	got, err := machineAccess(ctx, m.Store)
	if err != nil {
		return nil, err
	}
	return machineAccessDTO(got), nil
}

func (m *machineAccessServiceImpl) UpdateMachineAccess(ctx context.Context, req apisv1.MachineAccess) (*apisv1.MachineAccess, error) {
	got, err := machineAccess(ctx, m.Store)
	if err != nil {
		return nil, err
	}
	got.PersonalKeysOff, got.ServiceKeysOff, got.Globs = req.PersonalKeysOff, req.ServiceKeysOff, req.Globs
	got.ReadOnlyUsers, got.ReadOnlyGroups = trimmedNames(req.ReadOnlyUsers), trimmedNames(req.ReadOnlyGroups)
	if err := m.Store.Put(ctx, got); errors.Is(err, datastore.ErrRecordNotExist) {
		err = m.Store.Add(ctx, got)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return machineAccessDTO(got), nil
}

// TokenIntegrationService keeps the providers machines sign in with, and
// signs a token in as the service account its integration's rules name.
type TokenIntegrationService interface {
	ListTokenIntegrations(ctx context.Context) (*apisv1.ListTokenIntegrationsResponse, error)
	GetTokenIntegration(ctx context.Context, name string) (*apisv1.TokenIntegration, error)
	CreateTokenIntegration(ctx context.Context, req apisv1.TokenIntegration) (*apisv1.TokenIntegration, error)
	// UpdateTokenIntegration replaces everything but the name and when it was last used.
	UpdateTokenIntegration(ctx context.Context, name string, req apisv1.TokenIntegration) (*apisv1.TokenIntegration, error)
	DeleteTokenIntegration(ctx context.Context, name string) error
	// SignIn is who a token acts as and what it may do, if an enabled
	// integration trusts it and one of its rules matches.
	SignIn(ctx context.Context, token string) (*TokenSignIn, error)
	// TestToken is what a token would sign in as, or why not, signing nothing in.
	TestToken(ctx context.Context, token string) (*apisv1.TokenTestResult, error)
	// ApplyInstalled makes the integrations the install declares, their
	// service accounts and those accounts' grants, as they are in ins.
	ApplyInstalled(ctx context.Context, ins []apisv1.TokenIntegration) error
}

// TokenSignIn is a token signed in through an integration's rule.
type TokenSignIn struct {
	Integration string
	Rule        string
	// Subject is the token's sub, for the log.
	Subject     string
	Account     string
	Permissions []string
	Rules       []model.PermissionRule
	HubLabels   []string
}

type tokenIntegrationServiceImpl struct {
	Store datastore.DataStore `inject:"datastore"`
	// Portal is whether this VelaUX is a Global Portal, whose rules may also
	// manage its hubs and be limited to some of them.
	Portal bool

	mu        sync.Mutex
	verifiers map[string]cachedVerifier
}

// verifierSource is what a verifier is built from; a verifier is used only
// while its integration still holds the same.
type verifierSource struct {
	issuer, audience, jwksURL, caBundle string
}

// cachedVerifier is a verifier and what it was built from.
type cachedVerifier struct {
	source   verifierSource
	verifier *oidc.IDTokenVerifier
}

// NewTokenIntegrationService keeps token integrations, on a Global Portal when portal is true.
func NewTokenIntegrationService(portal bool) TokenIntegrationService {
	return &tokenIntegrationServiceImpl{Portal: portal}
}

// ProviderToken is whether token looks like a provider's (a JWT naming an
// issuer other than VelaUX's own), to be checked by a token integration.
func ProviderToken(token string) bool {
	iss := unverifiedIssuer(token)
	return iss != "" && iss != jwtIssuer
}

// tokenUseInterval is how often a token integration's last use is recorded
// for the same subject.
const tokenUseInterval = time.Minute

// tokenSigningAlgs are the signatures a provider's token may carry; never none, never a shared secret.
var tokenSigningAlgs = []string{oidc.RS256, oidc.RS384, oidc.RS512, oidc.ES256, oidc.ES384, oidc.ES512, oidc.PS256, oidc.PS384, oidc.PS512}

func knownIntegrationType(t string) bool {
	switch t {
	case model.TokenIntegrationOkta, model.TokenIntegrationGitHub, model.TokenIntegrationKubernetes, model.TokenIntegrationOIDC:
		return true
	}
	return false
}

// trustedURL is an https URL, or plain http to this machine.
func trustedURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme == schemeHTTPS {
		return true
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	return u.Scheme == schemeHTTP && (host == "localhost" || (ip != nil && ip.IsLoopback()))
}

func (s *tokenIntegrationServiceImpl) get(ctx context.Context, name string) (*model.TokenIntegration, error) {
	in := &model.TokenIntegration{Name: name}
	if err := s.Store.Get(ctx, in); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrTokenIntegrationNotFound
		}
		return nil, err
	}
	return in, nil
}

func (s *tokenIntegrationServiceImpl) list(ctx context.Context) ([]*model.TokenIntegration, error) {
	entities, err := s.Store.List(ctx, &model.TokenIntegration{}, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	out := make([]*model.TokenIntegration, 0, len(entities))
	for _, e := range entities {
		out = append(out, e.(*model.TokenIntegration))
	}
	return out, nil
}

func (s *tokenIntegrationServiceImpl) ListTokenIntegrations(ctx context.Context) (*apisv1.ListTokenIntegrationsResponse, error) {
	all, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	resp := &apisv1.ListTokenIntegrationsResponse{Integrations: []apisv1.TokenIntegration{}}
	uses := lastUses(ctx, s.Store, model.LastUseTokenIntegration)
	for _, in := range all {
		resp.Integrations = append(resp.Integrations, *tokenIntegrationDTO(in, uses[in.Name]))
	}
	return resp, nil
}

func (s *tokenIntegrationServiceImpl) GetTokenIntegration(ctx context.Context, name string) (*apisv1.TokenIntegration, error) {
	in, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	return tokenIntegrationDTO(in, lastUse(ctx, s.Store, model.LastUseTokenIntegration, name)), nil
}

func (s *tokenIntegrationServiceImpl) CreateTokenIntegration(ctx context.Context, req apisv1.TokenIntegration) (*apisv1.TokenIntegration, error) {
	in := &model.TokenIntegration{Name: req.Name}
	if err := s.fill(ctx, in, req); err != nil {
		return nil, err
	}
	if err := s.Store.Add(ctx, in); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrTokenIntegrationExists
		}
		return nil, err
	}
	klog.Infof("token integration %s created for issuer %s", in.Name, in.Issuer)
	return tokenIntegrationDTO(in, model.LastUse{}), nil
}

func (s *tokenIntegrationServiceImpl) UpdateTokenIntegration(ctx context.Context, name string, req apisv1.TokenIntegration) (*apisv1.TokenIntegration, error) {
	in, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	if in.Installed {
		return nil, bcode.ErrTokenIntegrationInstalled
	}
	if err := s.fill(ctx, in, req); err != nil {
		return nil, err
	}
	if err := s.Store.Put(ctx, in); err != nil {
		return nil, err
	}
	s.forgetVerifier(name)
	klog.Infof("token integration %s updated", name)
	return tokenIntegrationDTO(in, lastUse(ctx, s.Store, model.LastUseTokenIntegration, name)), nil
}

func (s *tokenIntegrationServiceImpl) DeleteTokenIntegration(ctx context.Context, name string) error {
	in, err := s.get(ctx, name)
	if err != nil {
		return err
	}
	if in.Installed {
		return bcode.ErrTokenIntegrationInstalled
	}
	if err := s.Store.Delete(ctx, &model.TokenIntegration{Name: name}); err != nil {
		return err
	}
	s.forgetVerifier(name)
	forgetUse(ctx, s.Store, model.LastUseTokenIntegration, name)
	klog.Infof("token integration %s deleted", name)
	return nil
}

// fill checks req and sets in from it, keeping in's name. A
// rule kept with its account keeps when it was saved, unless the account
// was made since: saving it again points it at the account as it is now.
func (s *tokenIntegrationServiceImpl) fill(ctx context.Context, in *model.TokenIntegration, req apisv1.TokenIntegration) error {
	if in.Name == "" || !knownIntegrationType(req.Type) || !trustedURL(req.Issuer) || strings.TrimSpace(req.Audience) == "" ||
		(req.JWKSURL != "" && !trustedURL(req.JWKSURL)) {
		return bcode.ErrTokenIntegrationInvalid
	}
	if req.CABundle != "" && !x509.NewCertPool().AppendCertsFromPEM([]byte(req.CABundle)) {
		return bcode.ErrTokenIntegrationInvalid
	}
	// A token is matched to the first integration trusting its issuer and
	// audience, so a second would never see a token.
	all, err := s.list(ctx)
	if err != nil {
		return err
	}
	for _, other := range all {
		if other.Name != in.Name && other.Issuer == strings.TrimSpace(req.Issuer) && other.Audience == strings.TrimSpace(req.Audience) {
			return bcode.ErrTokenIntegrationSameIssuer
		}
	}
	access, err := machineAccess(ctx, s.Store)
	if err != nil {
		return err
	}
	saved := map[string]model.TokenRule{}
	for _, r := range in.Rules {
		saved[r.ID] = r
	}
	now := time.Now()
	rules := make([]model.TokenRule, 0, len(req.Rules))
	for _, r := range req.Rules {
		rule, err := s.rule(ctx, r, access.Globs, in.Installed)
		if err != nil {
			return err
		}
		rule.ID, rule.CreatedAt = r.ID, now
		if old, ok := saved[r.ID]; ok && r.ID != "" && old.Account == rule.Account {
			rule.CreatedAt = old.CreatedAt
		}
		if rule.ID == "" {
			if rule.ID, err = randomHex(4); err != nil {
				return err
			}
		}
		account := &model.User{Name: rule.Account}
		if err := s.Store.Get(ctx, account); err == nil && account.CreateTime.After(rule.CreatedAt) {
			rule.CreatedAt = now
		}
		rules = append(rules, rule)
	}
	in.Alias, in.Type, in.Issuer, in.Audience = req.Alias, req.Type, strings.TrimSpace(req.Issuer), strings.TrimSpace(req.Audience)
	in.JWKSURL, in.CABundle, in.Disabled, in.Rules = req.JWKSURL, req.CABundle, req.Disabled, rules
	return nil
}

// rule is r checked: claims it can match, a service account made here, and
// what it may do as a service access key may.
func (s *tokenIntegrationServiceImpl) rule(ctx context.Context, r apisv1.TokenRule, globs, installed bool) (model.TokenRule, error) {
	if len(r.Claims) == 0 {
		return model.TokenRule{}, bcode.ErrTokenRuleClaims
	}
	claims := make([]model.ClaimMatch, 0, len(r.Claims))
	for _, c := range r.Claims {
		c.Claim, c.Value = strings.TrimSpace(c.Claim), strings.TrimSpace(c.Value)
		switch {
		case c.Claim == "" || c.Value == "":
			return model.TokenRule{}, bcode.ErrTokenRuleClaims
		case c.Op == model.ClaimGlob && !globs:
			return model.TokenRule{}, bcode.ErrTokenRuleGlob
		case c.Op == model.ClaimGlob:
			if _, err := path.Match(c.Value, ""); err != nil {
				return model.TokenRule{}, bcode.ErrTokenRuleClaims
			}
		case c.Op != model.ClaimEquals && c.Op != model.ClaimPrefix:
			return model.TokenRule{}, bcode.ErrTokenRuleClaims
		}
		claims = append(claims, model.ClaimMatch{Claim: c.Claim, Op: c.Op, Value: c.Value})
	}
	held, err := keyLimits(ctx, s.Store, apisv1.CreateServiceKeyRequest{Scope: model.ServiceKeyScopeService, Permissions: r.Permissions, Rules: r.Rules, HubLabels: r.HubLabels}, s.Portal)
	if err != nil {
		return model.TokenRule{}, err
	}
	keys := &serviceKeyServiceImpl{Store: s.Store}
	if err := keys.checkAccountFor(ctx, apisv1.CreateServiceKeyRequest{Scope: model.ServiceKeyScopeService, Account: r.Account}, installed); err != nil {
		if errors.Is(err, bcode.ErrServiceKeyAccount) {
			return model.TokenRule{}, bcode.ErrTokenRuleAccount
		}
		return model.TokenRule{}, err
	}
	return model.TokenRule{Claims: claims, Account: r.Account, Permissions: held.Sets, Rules: held.Rules, HubLabels: held.HubLabels}, nil
}

// tokenIntegrationDTO is in as the API shows it, with its last use.
func tokenIntegrationDTO(in *model.TokenIntegration, use model.LastUse) *apisv1.TokenIntegration {
	out := &apisv1.TokenIntegration{
		Name: in.Name, Alias: in.Alias, Type: in.Type, Issuer: in.Issuer, Audience: in.Audience,
		JWKSURL: in.JWKSURL, CABundle: in.CABundle, Disabled: in.Disabled, Installed: in.Installed, Rules: []apisv1.TokenRule{},
		CreateTime: in.CreateTime, LastUsedAt: use.At, LastUsedBy: use.By,
	}
	for _, r := range in.Rules {
		rule := apisv1.TokenRule{ID: r.ID, Account: r.Account, Permissions: r.Permissions, Rules: dtoRules(r.Rules), HubLabels: r.HubLabels}
		for _, c := range r.Claims {
			rule.Claims = append(rule.Claims, apisv1.ClaimMatch{Claim: c.Claim, Op: c.Op, Value: c.Value})
		}
		out.Rules = append(out.Rules, rule)
	}
	return out
}

// verifier checks tokens against in's issuer, audience and signing keys,
// found by OIDC discovery or at its JWKS URL, kept while in's issuer,
// audience, JWKS URL and CA stay as they are, whichever replica changes them.
func (s *tokenIntegrationServiceImpl) verifier(ctx context.Context, in *model.TokenIntegration) (*oidc.IDTokenVerifier, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	source := verifierSource{issuer: in.Issuer, audience: in.Audience, jwksURL: in.JWKSURL, caBundle: in.CABundle}
	if cached, ok := s.verifiers[in.Name]; ok && cached.source == source {
		return cached.verifier, nil
	}
	client := &http.Client{Timeout: 10 * time.Second}
	if in.CABundle != "" {
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM([]byte(in.CABundle))
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	}
	// The keys are read again later, after this request has ended.
	keysCtx := oidc.ClientContext(context.WithoutCancel(ctx), client)
	config := &oidc.Config{ClientID: in.Audience, SupportedSigningAlgs: tokenSigningAlgs}
	var v *oidc.IDTokenVerifier
	if in.JWKSURL != "" {
		v = oidc.NewVerifier(in.Issuer, oidc.NewRemoteKeySet(keysCtx, in.JWKSURL), config)
	} else {
		provider, err := oidc.NewProvider(keysCtx, in.Issuer)
		if err != nil {
			return nil, err
		}
		v = provider.Verifier(config)
	}
	if s.verifiers == nil {
		s.verifiers = map[string]cachedVerifier{}
	}
	s.verifiers[in.Name] = cachedVerifier{source: source, verifier: v}
	return v, nil
}

func (s *tokenIntegrationServiceImpl) forgetVerifier(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.verifiers, name)
}

// verify is the enabled integration that trusts token, and the token's
// claims; problem says why none does.
func (s *tokenIntegrationServiceImpl) verify(ctx context.Context, token string) (in *model.TokenIntegration, claims map[string]interface{}, problem string, err error) {
	iss := unverifiedIssuer(token)
	if iss == "" {
		return nil, nil, "it is not a signed token naming its issuer", nil
	}
	all, err := s.list(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	problem = "no enabled token integration has the issuer " + iss
	for _, candidate := range all {
		if candidate.Disabled || candidate.Issuer != iss {
			continue
		}
		in = candidate
		v, verr := s.verifier(ctx, candidate)
		if verr != nil {
			problem = "reading " + candidate.Name + "'s signing keys: " + verr.Error()
			continue
		}
		tok, verr := v.Verify(ctx, token)
		if verr != nil {
			problem = verr.Error()
			continue
		}
		claims = map[string]interface{}{}
		if err := tok.Claims(&claims); err != nil {
			return nil, nil, "", err
		}
		return candidate, claims, "", nil
	}
	return in, nil, problem, nil
}

// firstRule is the index of in's first rule whose claims all match, or -1.
func firstRule(in *model.TokenIntegration, claims map[string]interface{}, globs bool) int {
	for i, r := range in.Rules {
		matched := true
		for _, c := range r.Claims {
			if !claimMatches(claims[c.Claim], c, globs) {
				matched = false
				break
			}
		}
		if matched && len(r.Claims) > 0 {
			return i
		}
	}
	return -1
}

// claimMatches is a claim's value matching m: text, or a list holding text
// that does. Anything else, such as a number, never matches.
func claimMatches(v interface{}, m model.ClaimMatch, globs bool) bool {
	switch x := v.(type) {
	case string:
		switch m.Op {
		case model.ClaimEquals:
			return x == m.Value
		case model.ClaimPrefix:
			return strings.HasPrefix(x, m.Value)
		case model.ClaimGlob:
			ok, err := path.Match(m.Value, x)
			return globs && err == nil && ok
		}
	case []interface{}:
		for _, e := range x {
			if claimMatches(e, m, globs) {
				return true
			}
		}
	}
	return false
}

// account is nil if rule may act as its account now: a service account made
// here, enabled, and not made again since the rule was saved.
func (s *tokenIntegrationServiceImpl) account(ctx context.Context, rule model.TokenRule) error {
	user := &model.User{Name: rule.Account}
	if err := s.Store.Get(ctx, user); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrTokenAccount
		}
		return err
	}
	if user.Disabled {
		return bcode.ErrUserDisabled
	}
	if !user.Service || user.FromPortal || user.CreateTime.After(rule.CreatedAt) {
		return bcode.ErrTokenAccount
	}
	return nil
}

func (s *tokenIntegrationServiceImpl) SignIn(ctx context.Context, token string) (*TokenSignIn, error) {
	in, claims, problem, err := s.verify(ctx, token)
	if err != nil {
		return nil, err
	}
	if claims == nil {
		klog.Warningf("token refused: %s", problem)
		return nil, bcode.ErrTokenUntrusted
	}
	access, err := machineAccess(ctx, s.Store)
	if err != nil {
		return nil, err
	}
	subject, _ := claims["sub"].(string)
	i := firstRule(in, claims, access.Globs)
	if i < 0 {
		klog.Warningf("token from %s for %q refused: no rule matches", in.Name, subject)
		return nil, bcode.ErrTokenNoRule
	}
	rule := in.Rules[i]
	if err := s.account(ctx, rule); err != nil {
		klog.Warningf("token from %s for %q refused: rule %s cannot act as %q", in.Name, subject, rule.ID, rule.Account)
		return nil, err
	}
	recordUse(ctx, s.Store, model.LastUseTokenIntegration, in.Name, subject, tokenUseInterval)
	return &TokenSignIn{Integration: in.Name, Rule: rule.ID, Subject: subject, Account: rule.Account, Permissions: rule.Permissions, Rules: rule.Rules, HubLabels: rule.HubLabels}, nil
}

func (s *tokenIntegrationServiceImpl) TestToken(ctx context.Context, token string) (*apisv1.TokenTestResult, error) {
	in, claims, problem, err := s.verify(ctx, token)
	if err != nil {
		return nil, err
	}
	res := &apisv1.TokenTestResult{Problem: problem}
	if in != nil {
		res.Integration = in.Name
	}
	if claims == nil {
		return res, nil
	}
	res.Verified, res.Claims = true, claims
	access, err := machineAccess(ctx, s.Store)
	if err != nil {
		return nil, err
	}
	i := firstRule(in, claims, access.Globs)
	if i < 0 {
		res.Problem = "no rule matches it"
		return res, nil
	}
	rule := in.Rules[i]
	res.Rule, res.Account, res.Permissions, res.Rules, res.HubLabels = i+1, rule.Account, rule.Permissions, dtoRules(rule.Rules), rule.HubLabels
	if err := s.account(ctx, rule); err != nil {
		var b *bcode.Bcode
		if errors.As(err, &b) {
			res.Problem = b.Message
		} else {
			return nil, err
		}
	}
	return res, nil
}
