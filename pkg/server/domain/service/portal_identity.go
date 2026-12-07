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
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/coreos/go-oidc"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const (
	// portalSigningSecret holds the key a portal signs its local users' identities with.
	portalSigningSecret = "velaux-portal-signing"
	// loginSecretPrefix starts the Secret keeping a user's login provider tokens.
	loginSecretPrefix = "velaux-login-"
	// identityRenewAt is how far through its life, in percent, a token is
	// replaced rather than sent again.
	identityRenewAt = 80
	// identityMargin is how much life a token that does not say when it was
	// issued must have left to be sent.
	identityMargin = time.Minute
)

// PortalIdentityService proves to hubs who the portal is calling for.
type PortalIdentityService interface {
	// KeepLogin keeps the tokens a user signed in to the login provider
	// with, so the portal can prove who they are to hubs while they are away.
	KeepLogin(ctx context.Context, user string, token *oauth2.Token) error
	// ForgetLogin drops what is kept of a user's sign-in.
	ForgetLogin(ctx context.Context, user string) error
	// IdentityFor is the token proving user to the hub whose key has keyID:
	// their login provider's ID token, renewed as needed, or for a local
	// user one the portal signs. A password session whose kept provider
	// sign-in has ended is signed for as a local user. For a service account
	// a CI job signed in as, the token names the job's own, which goes beside it.
	IdentityFor(ctx context.Context, user, keyID string) (string, error)
	// LimitFor is a token proving to the hub whose key is keyID the
	// permission sets and own rules a call made with a key or CI token is held to.
	LimitFor(ctx context.Context, sets []string, rules []model.PermissionRule, keyID string) (string, error)
	// PublicKey is the portal's Ed25519 public key, base64, for hubs to trust.
	PublicKey(ctx context.Context) (string, error)
	// GroupsOf is the login provider groups user signed in with, and whether
	// they are held to them: a service account is not.
	GroupsOf(ctx context.Context, user string) ([]string, bool, error)
	// GroupsFor is a token proving to the hub whose service key is keyID the
	// SCIM groups user is in, none among them; "" for a service account.
	GroupsFor(ctx context.Context, user, keyID string) (string, error)
}

type portalIdentityServiceImpl struct {
	Store      datastore.DataStore `inject:"datastore"`
	KubeClient client.Client       `inject:"kubeClient"`
	// Namespace holds the portal's signing key and its users' login tokens.
	Namespace string
	// keep is whether sign-ins are kept: only a portal calls hubs.
	keep bool

	now   func() time.Time
	oauth func(context.Context) (*oauth2.Config, error)

	mu      sync.Mutex
	signing ed25519.PrivateKey
	tokens  map[string]string
	// renewing is one renewal of a user's sign-in at a time: the provider
	// takes each refresh token once.
	renewing singleflight.Group
}

// NewPortalIdentityService proves to hubs who the portal is calling for,
// keeping what it needs in namespace. Only a portal (portal true) keeps
// users' sign-ins.
func NewPortalIdentityService(namespace string, portal bool) PortalIdentityService {
	return &portalIdentityServiceImpl{Namespace: namespace, keep: portal}
}

func (p *portalIdentityServiceImpl) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// oauthConfig is how the portal renews tokens with its login provider.
func (p *portalIdentityServiceImpl) oauthConfig(ctx context.Context) (*oauth2.Config, error) {
	if p.oauth != nil {
		return p.oauth(ctx)
	}
	dex, err := getDexConfig(ctx, p.KubeClient)
	if err != nil {
		return nil, err
	}
	if len(dex.StaticClients) == 0 {
		return nil, bcode.ErrInvalidDexConfig
	}
	provider, err := oidc.NewProvider(ctx, dex.Issuer)
	if err != nil {
		return nil, err
	}
	c := dex.StaticClients[0]
	return &oauth2.Config{ClientID: c.ID, ClientSecret: c.Secret, Endpoint: provider.Endpoint()}, nil
}

// tokenFresh is a token less than identityRenewAt percent through its life,
// from when it was issued to when it ends.
func tokenFresh(token string, now time.Time) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var c struct {
		Iat int64 `json:"iat"`
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(body, &c) != nil || c.Exp == 0 {
		return false
	}
	end := time.Unix(c.Exp, 0)
	if c.Iat == 0 || c.Iat >= c.Exp {
		return end.Sub(now) > identityMargin
	}
	start := time.Unix(c.Iat, 0)
	return now.Before(start.Add(end.Sub(start) * identityRenewAt / 100))
}

func loginSecretName(user string) string {
	sum := sha256.Sum256([]byte(user))
	return loginSecretPrefix + hex.EncodeToString(sum[:10])
}

func (p *portalIdentityServiceImpl) KeepLogin(ctx context.Context, user string, token *oauth2.Token) error {
	idToken, _ := token.Extra("id_token").(string)
	if !p.keep || (token.RefreshToken == "" && idToken == "") {
		return nil
	}
	p.mu.Lock()
	delete(p.tokens, "login\x00"+user)
	p.mu.Unlock()
	return p.saveLogin(ctx, user, token.RefreshToken, idToken)
}

func (p *portalIdentityServiceImpl) ForgetLogin(ctx context.Context, user string) error {
	if !p.keep {
		return nil
	}
	p.mu.Lock()
	delete(p.tokens, "login\x00"+user)
	p.mu.Unlock()
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: p.Namespace, Name: loginSecretName(user)}}
	if err := p.KubeClient.Delete(ctx, secret); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (p *portalIdentityServiceImpl) saveLogin(ctx context.Context, user, refresh, idToken string) error {
	data := map[string][]byte{"refreshToken": []byte(refresh), "idToken": []byte(idToken)}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Namespace:   p.Namespace,
		Name:        loginSecretName(user),
		Labels:      map[string]string{"velaux.oam.dev/login": "true"},
		Annotations: map[string]string{"velaux.oam.dev/user": user},
	}, Data: data}
	var existing corev1.Secret
	err := p.KubeClient.Get(ctx, client.ObjectKeyFromObject(secret), &existing)
	switch {
	case apierrors.IsNotFound(err):
		return p.KubeClient.Create(ctx, secret)
	case err != nil:
		return err
	}
	existing.Data = data
	return p.KubeClient.Update(ctx, &existing)
}

type signInViaKey struct{}

// WithSignInVia is ctx for a call made in a session signed in via
// model.SignInPassword or model.SignInSSO. A password session whose kept SSO
// sign-in has ended is sent as the portal's own user, held to each hub's
// ceiling, rather than refused.
func WithSignInVia(ctx context.Context, via string) context.Context {
	return context.WithValue(ctx, signInViaKey{}, via)
}

// SignInViaFrom is how ctx's session signed in, or "" outside one.
func SignInViaFrom(ctx context.Context) string {
	v, _ := ctx.Value(signInViaKey{}).(string)
	return v
}

func (p *portalIdentityServiceImpl) IdentityFor(ctx context.Context, user, keyID string) (string, error) {
	u := &model.User{Name: user}
	if err := p.Store.Get(ctx, u); err != nil {
		return "", err
	}
	if u.Disabled {
		return "", bcode.ErrUserDisabled
	}
	// A job's note is signed afresh each call: jobs are many and short-lived.
	if job := JobTokenFrom(ctx); u.Service && job != "" {
		key, err := p.signingKey(ctx)
		if err != nil {
			return "", err
		}
		return signPortalJob(key, keyID, user, job, p.clock(), portalIdentityLifetime)
	}
	if u.Service {
		return p.signed(ctx, "service\x00"+user+"\x00"+keyID, func(key ed25519.PrivateKey) (string, error) {
			return signPortalServiceAccount(key, keyID, user, p.clock(), portalIdentityLifetime)
		})
	}
	if u.DexSub != "" {
		tok, err := p.loginToken(ctx, user)
		if !errors.Is(err, bcode.ErrIdentityExpired) || SignInViaFrom(ctx) != model.SignInPassword {
			return tok, err
		}
	}
	if u.Email == "" {
		return "", bcode.ErrIdentityNoEmail
	}
	return p.signed(ctx, "signed\x00"+user+"\x00"+keyID, func(key ed25519.PrivateKey) (string, error) {
		return signPortalIdentity(key, keyID, user, u.Email, p.clock(), portalIdentityLifetime)
	})
}

func (p *portalIdentityServiceImpl) LimitFor(ctx context.Context, sets []string, rules []model.PermissionRule, keyID string) (string, error) {
	key, err := p.signingKey(ctx)
	if err != nil {
		return "", err
	}
	return signPortalLimit(key, keyID, sets, rules, p.clock(), portalIdentityLifetime)
}

func (p *portalIdentityServiceImpl) GroupsOf(ctx context.Context, user string) ([]string, bool, error) {
	u := &model.User{Name: user}
	if err := p.Store.Get(ctx, u); err != nil {
		return nil, false, err
	}
	if u.Service {
		return nil, false, nil
	}
	if u.DexSub == "" {
		return nil, true, nil
	}
	tok, err := p.loginToken(ctx, user)
	if err != nil {
		// A password session is sent as the portal's own user, with no
		// groups; any other ended sign-in fails where the call is made.
		return nil, errors.Is(err, bcode.ErrIdentityExpired) && SignInViaFrom(ctx) == model.SignInPassword, nil
	}
	return unverifiedGroups(tok), true, nil
}

// unverifiedGroups is the groups an ID token the portal keeps names, read
// without checking it: it was checked when the portal was given it.
func unverifiedGroups(token string) []string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var c identityClaims
	if json.Unmarshal(body, &c) != nil {
		return nil
	}
	return c.Groups
}

// signed is the token sign makes with the portal's key, reused under
// cacheKey while it has time left.
func (p *portalIdentityServiceImpl) signed(ctx context.Context, cacheKey string, sign func(ed25519.PrivateKey) (string, error)) (string, error) {
	if tok := p.cachedToken(cacheKey); tok != "" {
		return tok, nil
	}
	key, err := p.signingKey(ctx)
	if err != nil {
		return "", err
	}
	tok, err := sign(key)
	if err != nil {
		return "", err
	}
	p.cacheToken(cacheKey, tok)
	return tok, nil
}

func (p *portalIdentityServiceImpl) cachedToken(key string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if tok, ok := p.tokens[key]; ok && tokenFresh(tok, p.clock()) {
		return tok
	}
	return ""
}

func (p *portalIdentityServiceImpl) cacheToken(key, tok string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tokens == nil {
		p.tokens = map[string]string{}
	}
	p.tokens[key] = tok
}

// loginToken is a signed-in user's ID token: the one kept, or, once that is
// mostly through its life, a new one from the login provider.
func (p *portalIdentityServiceImpl) loginToken(ctx context.Context, user string) (string, error) {
	cacheKey := "login\x00" + user
	if tok := p.cachedToken(cacheKey); tok != "" {
		return tok, nil
	}
	tok, err, _ := p.renewing.Do(user, func() (interface{}, error) {
		if tok := p.cachedToken(cacheKey); tok != "" {
			return tok, nil
		}
		return p.renewLogin(context.WithoutCancel(ctx), user)
	})
	if err != nil {
		return "", err
	}
	return tok.(string), nil
}

// renewLogin is a signed-in user's kept ID token, renewed with their refresh
// token if it is mostly through its life.
func (p *portalIdentityServiceImpl) renewLogin(ctx context.Context, user string) (string, error) {
	cacheKey := "login\x00" + user
	var secret corev1.Secret
	if err := p.KubeClient.Get(ctx, client.ObjectKey{Namespace: p.Namespace, Name: loginSecretName(user)}, &secret); err != nil {
		if apierrors.IsNotFound(err) {
			return "", bcode.ErrIdentityExpired
		}
		return "", err
	}
	if tok := string(secret.Data["idToken"]); tokenFresh(tok, p.clock()) {
		p.cacheToken(cacheKey, tok)
		return tok, nil
	}
	refresh := string(secret.Data["refreshToken"])
	if refresh == "" {
		return "", bcode.ErrIdentityExpired
	}
	conf, err := p.oauthConfig(ctx)
	if err != nil {
		return "", err
	}
	renewed, err := conf.TokenSource(ctx, &oauth2.Token{RefreshToken: refresh}).Token()
	if err != nil {
		klog.Warningf("renewing %q's sign-in: %s", user, err.Error())
		return "", bcode.ErrIdentityExpired
	}
	tok, _ := renewed.Extra("id_token").(string)
	if tok == "" {
		return "", bcode.ErrIdentityExpired
	}
	if renewed.RefreshToken != "" {
		refresh = renewed.RefreshToken
	}
	if err := p.saveLogin(ctx, user, refresh, tok); err != nil {
		return "", err
	}
	p.cacheToken(cacheKey, tok)
	return tok, nil
}

// signingKey is the portal's Ed25519 key, made and kept the first time.
func (p *portalIdentityServiceImpl) signingKey(ctx context.Context) (ed25519.PrivateKey, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.signing != nil {
		return p.signing, nil
	}
	var secret corev1.Secret
	err := p.KubeClient.Get(ctx, client.ObjectKey{Namespace: p.Namespace, Name: portalSigningSecret}, &secret)
	switch {
	case err == nil:
		seed := secret.Data["seed"]
		if len(seed) != ed25519.SeedSize {
			return nil, errors.New("the portal's signing key Secret holds no Ed25519 seed")
		}
		p.signing = ed25519.NewKeyFromSeed(seed)
		return p.signing, nil
	case !apierrors.IsNotFound(err):
		return nil, err
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	secret = corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: p.Namespace, Name: portalSigningSecret},
		Data:       map[string][]byte{"seed": key.Seed()},
	}
	if err := p.KubeClient.Create(ctx, &secret); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return nil, err
		}
		// Another portal replica made it first; use theirs.
		if err := p.KubeClient.Get(ctx, client.ObjectKey{Namespace: p.Namespace, Name: portalSigningSecret}, &secret); err != nil {
			return nil, err
		}
		if len(secret.Data["seed"]) != ed25519.SeedSize {
			return nil, errors.New("the portal's signing key Secret holds no Ed25519 seed")
		}
		key = ed25519.NewKeyFromSeed(secret.Data["seed"])
	} else {
		klog.Infof("the portal's signing key was made, in Secret %s/%s", p.Namespace, portalSigningSecret)
	}
	p.signing = key
	return key, nil
}

func (p *portalIdentityServiceImpl) PublicKey(ctx context.Context) (string, error) {
	key, err := p.signingKey(ctx)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)), nil
}
