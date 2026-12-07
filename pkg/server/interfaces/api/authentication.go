/*
Copyright 2022 The KubeVela Authors.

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

package api

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	restfulspec "github.com/emicklei/go-restful-openapi/v2"
	"github.com/emicklei/go-restful/v3"
	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
	"github.com/kubevela/velaux/pkg/server/utils/ratelimit"
)

type authentication struct {
	AuthenticationService service.AuthenticationService `inject:""`
	UserService           service.UserService           `inject:""`
}

// NewAuthentication is the  of authentication
func NewAuthentication() Interface {
	return &authentication{}
}

// sessionCheck refuses a session an admin has ended, on every authenticated
// request; the authentication API sets it from its service.
var sessionCheck func(ctx context.Context, claims *model.CustomClaims) error

// sessions validates every token the API accepts; it is the injected AuthenticationService.
var sessions service.AuthenticationService

func (c *authentication) GetWebServiceRoute() *restful.WebService {
	if c.AuthenticationService != nil {
		sessionCheck = c.AuthenticationService.SessionAllowed
		sessions = c.AuthenticationService
	}
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/auth").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for authentication manage")

	tags := []string{"authentication"}

	ws.Route(ws.POST("/login").To(c.login).
		Doc("handle login request").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Reads(apis.LoginRequest{}).
		Returns(200, "", apis.LoginResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.LoginResponse{}))

	ws.Route(ws.GET("/dex_config").To(c.getDexConfig).
		Doc("get Dex config").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "", apis.DexConfigResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.DexConfigResponse{}))

	ws.Route(ws.GET("/refresh_token").To(c.refreshToken).
		Doc("refresh token").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "", apis.RefreshTokenResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.RefreshTokenResponse{}))

	ws.Route(ws.POST("/logout").To(c.logout).
		Doc("end every session of the login user").
		// It reads no body, so it needs no content type.
		Consumes("*/*").
		Filter(authCheckFilter).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "", apis.EmptyResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.EmptyResponse{}))

	ws.Route(ws.GET("/login_type").To(c.getLoginType).
		Doc("get login type").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "", apis.GetLoginTypeResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.GetLoginTypeResponse{}))

	ws.Route(ws.GET("/user_info").To(c.getLoginUserInfo).
		Doc("get login user detail info").
		Filter(authCheckFilter).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "", apis.LoginUserInfoResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.LoginUserInfoResponse{}))

	ws.Route(ws.GET("/admin_configured").To(c.adminConfigured).
		Doc("check admin is configured").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "", apis.AdminConfiguredResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.AdminConfiguredResponse{}))

	ws.Route(ws.PUT("/init_admin").To(c.configureAdmin).
		Doc("initialize admin").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Reads(apis.InitAdminRequest{}).
		Returns(200, "", apis.InitAdminResponse{}).
		Returns(400, "", bcode.Bcode{}).
		Writes(apis.InitAdminResponse{}))

	return ws
}

func authCheckFilter(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
	if authTokenCheck(req.Request, res.ResponseWriter) {
		chain.ProcessFilter(req, res)
	}
}

// viewTokenCookie keeps the access token a view page was opened with, so the
// page's own requests (Cloud Shell's terminal asks for /token and opens a
// websocket) are authenticated without it in their query.
const viewTokenCookie = "velaux_view_token"

// authTokenCheck signs a request in, then holds it to its caller's share of calls.
func authTokenCheck(req *http.Request, res http.ResponseWriter) bool {
	return authenticate(req, res) && callAllowed(req, res)
}

// callLimits, loginLimits and loginSourceLimits bound how often a signed-in
// caller calls, a name is tried at sign-in from one address, and one address
// tries to sign in at all; nil is no limit.
var callLimits, loginLimits, loginSourceLimits *ratelimit.Limiter

// accountLimits holds accounts to limits of their own while callLimits is nil.
var accountLimits = ratelimit.Unlimited()

// UseRateLimits sets how often callers may call and try to sign in.
func UseRateLimits(calls, logins, loginSources *ratelimit.Limiter) {
	callLimits, loginLimits, loginSourceLimits = calls, logins, loginSources
}

// allowed is whether key may go on under lim, answering 429 with when to try again if not.
func allowed(req *http.Request, res http.ResponseWriter, lim *ratelimit.Limiter, key string) bool {
	ok, wait := lim.Allow(key)
	if !ok {
		res.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		bcode.ReturnHTTPError(req, res, bcode.ErrRateLimited)
	}
	return ok
}

// accountLimitFor is how long an account's own call limit is reused before it is read again.
const accountLimitFor = 30 * time.Second

// accountUsers reads each account's own call limit; nil is the server's for everyone.
var accountUsers service.UserService

// accountLimitsSeen keeps each account's own call limit, or none, as last read.
var accountLimitsSeen = struct {
	sync.Mutex
	m map[string]seenLimit
}{m: map[string]seenLimit{}}

type seenLimit struct {
	limit *model.CallLimit
	at    time.Time
}

// UseAccountLimits reads each account's own call limit from users.
func UseAccountLimits(users service.UserService) {
	accountUsers = users
	accountLimitsSeen.Lock()
	accountLimitsSeen.m = map[string]seenLimit{}
	accountLimitsSeen.Unlock()
}

// forgetAccountLimit reads user's limit again on their next call.
func forgetAccountLimit(user string) {
	accountLimitsSeen.Lock()
	delete(accountLimitsSeen.m, user)
	accountLimitsSeen.Unlock()
}

// accountLimit is user's own call limit, or nil for the server's.
func accountLimit(ctx context.Context, user string) *model.CallLimit {
	if accountUsers == nil || user == "" {
		return nil
	}
	accountLimitsSeen.Lock()
	seen, ok := accountLimitsSeen.m[user]
	accountLimitsSeen.Unlock()
	if ok && time.Since(seen.at) < accountLimitFor {
		return seen.limit
	}
	var limit *model.CallLimit
	if u, err := accountUsers.GetUser(ctx, user); err == nil && u != nil {
		limit = u.CallLimit
	}
	accountLimitsSeen.Lock()
	accountLimitsSeen.m[user] = seenLimit{limit: limit, at: time.Now()}
	accountLimitsSeen.Unlock()
	return limit
}

// allowedFor holds key to user's own call limit if they have one, else the server's.
func allowedFor(req *http.Request, res http.ResponseWriter, user, key string) bool {
	limit := accountLimit(req.Context(), user)
	if limit == nil {
		return allowed(req, res, callLimits, key)
	}
	limits := callLimits
	if limits == nil {
		limits = accountLimits
	}
	ok, wait := limits.AllowWith(key, limit.PerSecond, limit.Burst)
	if !ok {
		res.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		bcode.ReturnHTTPError(req, res, bcode.ErrRateLimited)
	}
	return ok
}

// counted marks, in a request's context, a request already counted against its caller.
type counted struct{}

// callAllowed holds a signed-in request to its caller's share: the user it
// acts as, and the key it came with, so a Global Portal calling for many
// users is limited per user. What a portal calls in the background has a
// share of its own, so it costs the user nothing. A request counts once,
// however many of its filters sign it in.
func callAllowed(req *http.Request, res http.ResponseWriter) bool {
	if req.Context().Value(counted{}) != nil {
		return true
	}
	user, _ := req.Context().Value(&apis.CtxKeyUser).(string)
	id, _ := req.Context().Value(&apis.CtxKeyServiceKey).(string)
	var ok bool
	switch {
	case service.InBackground(req.Context()):
		ok = allowed(req, res, callLimits, "background\x00"+id)
	case id != "":
		ok = allowedFor(req, res, user, "user\x00"+user+"\x00"+id)
	default:
		ok = allowedFor(req, res, user, "user\x00"+user)
	}
	if !ok {
		return false
	}
	*req = *req.WithContext(context.WithValue(req.Context(), counted{}, true))
	return true
}

// signInAllowed is whether a sign-in as name may be tried from where req came
// from, behind any trusted proxies. A try refused for its name costs the address nothing.
func signInAllowed(req *http.Request, res http.ResponseWriter, name string) bool {
	from := callerAddress(req)
	return (name == "" || allowed(req, res, loginLimits, name+"\x00"+from)) && allowed(req, res, loginSourceLimits, from)
}

func authenticate(req *http.Request, res http.ResponseWriter) bool {
	var tokenValue string
	fromQuery := false
	tokenHeader := req.Header.Get("Authorization")
	if tokenHeader != "" {
		splitted := strings.Split(tokenHeader, " ")
		if len(splitted) != 2 {
			bcode.ReturnHTTPError(req, res, bcode.ErrNotAuthorized)
			return false
		}
		tokenValue = splitted[1]
	}
	if tokenValue == "" && strings.HasPrefix(req.URL.Path, viewPrefix) {
		tokenValue = req.URL.Query().Get("token")
		fromQuery = tokenValue != ""
		if cookie, err := req.Cookie(viewTokenCookie); err == nil && tokenValue == "" {
			tokenValue = cookie.Value
		}
	}
	if tokenValue == "" {
		bcode.ReturnHTTPError(req, res, bcode.ErrNotAuthorized)
		return false
	}
	if strings.HasPrefix(tokenValue, service.ServiceKeyPrefix) {
		return serviceKeyCheck(req, res, tokenValue)
	}
	if strings.HasPrefix(tokenValue, service.ScimSecretPrefix) {
		bcode.ReturnHTTPError(req, res, bcode.ErrScimSecretElsewhere)
		return false
	}
	if service.ProviderToken(tokenValue) {
		return providerTokenCheck(req, res, tokenValue)
	}
	if sessions == nil {
		bcode.ReturnHTTPError(req, res, bcode.ErrNotAuthorized)
		return false
	}
	token, user, err := sessions.ValidateToken(req.Context(), tokenValue, service.GrantTypeAccess)
	if err != nil {
		bcode.ReturnHTTPError(req, res, err)
		return false
	}
	if sessionCheck != nil {
		if err := sessionCheck(req.Context(), token); err != nil {
			bcode.ReturnHTTPError(req, res, err)
			return false
		}
	}
	if fromQuery {
		http.SetCookie(res, &http.Cookie{
			Name:     viewTokenCookie,
			Value:    tokenValue,
			Path:     viewPrefix,
			Expires:  time.Unix(token.ExpiresAt, 0),
			HttpOnly: true,
			Secure:   req.TLS != nil || req.Header.Get("X-Forwarded-Proto") == "https",
			SameSite: http.SameSiteStrictMode,
		})
	}
	newReq := req.WithContext(context.WithValue(req.Context(), &apis.CtxKeyUser, token.Username))
	newReq = newReq.WithContext(context.WithValue(newReq.Context(), &apis.CtxKeyUserModel, user))
	newReq = newReq.WithContext(context.WithValue(newReq.Context(), &apis.CtxKeyToken, tokenValue))
	newReq = newReq.WithContext(service.WithSignInVia(newReq.Context(), token.SignedInVia()))
	*req = *newReq
	return true
}

// ActAsHeader names the user a request with a service key acts as, where the
// hub allows a portal to name users without proving who they are.
const ActAsHeader = "X-VelaUX-Act-As"

// IdentityHeader carries the token proving who a portal is calling for.
const IdentityHeader = "X-VelaUX-Identity"

// JobHeader carries a CI job's own token from a portal to a hub, for the hub
// to check the job itself.
const JobHeader = "X-VelaUX-Job"

// serviceKeys checks service keys, and actingUsers finds or creates the user a
// key acts as; without them, every service key is refused.
var (
	serviceKeys service.ServiceKeyService
	actingUsers service.UserService
	portalTrust service.PortalTrustService
)

// tokenIntegrations signs in machines with their providers' tokens; without
// it, every such token is refused.
var tokenIntegrations service.TokenIntegrationService

// UseTokenIntegrations is how requests with a provider's token are checked.
func UseTokenIntegrations(in service.TokenIntegrationService) {
	tokenIntegrations = in
}

// providerTokenCheck lets a provider's token through as the service account
// its integration's rule names, held to the rule's permission sets.
func providerTokenCheck(req *http.Request, res http.ResponseWriter, token string) bool {
	if tokenIntegrations == nil {
		bcode.ReturnHTTPError(req, res, bcode.ErrTokenUntrusted)
		return false
	}
	in, err := tokenIntegrations.SignIn(req.Context(), token)
	if err != nil {
		bcode.ReturnHTTPError(req, res, err)
		return false
	}
	klog.Infof("token from %s (%q, rule %s) acts as %q: %s %s", in.Integration, in.Subject, in.Rule, in.Account, req.Method, req.URL.Path)
	ctx := service.WithHubLabels(service.WithKeyLimit(req.Context(), in.Permissions, in.Rules), in.HubLabels)
	ctx = service.WithJobToken(ctx, token)
	*req = *req.WithContext(context.WithValue(ctx, &apis.CtxKeyUser, in.Account))
	return true
}

// UseServiceKeys is how requests with a service key are checked.
func UseServiceKeys(keys service.ServiceKeyService, users service.UserService, trust service.PortalTrustService) {
	serviceKeys, actingUsers, portalTrust = keys, users, trust
}

// serviceKeyCheck lets a request with a service key through as the user it
// names, which the rest of the chain treats exactly as a signed-in user.
// keyOnly is the calls a service key makes as itself, naming no user: a
// portal's health check, reading and rotating the key, and reading what the
// hub trusts the key's portal with.
func keyOnly(req *http.Request) bool {
	path := strings.TrimSuffix(req.URL.Path, "/")
	switch {
	case req.Method == http.MethodGet && path == versionPrefix+"/system_info":
		return true
	case req.Method == http.MethodGet && path == versionPrefix+"/service_keys/self":
		return true
	case req.Method == http.MethodPost && path == versionPrefix+"/service_keys/self/rotate":
		return true
	case req.Method == http.MethodGet && path == versionPrefix+"/service_keys/self/trust":
		return true
	}
	return false
}

// trustedProxies are the networks whose X-Forwarded-For is believed.
var trustedProxies []*net.IPNet

// TrustProxies sets the networks (CIDRs) of the proxies in front of VelaUX,
// whose X-Forwarded-For names the caller.
func TrustProxies(cidrs []string) error {
	var nets []*net.IPNet
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(strings.TrimSpace(c))
		if err != nil {
			return fmt.Errorf("trusted proxy %q: %w", c, err)
		}
		nets = append(nets, n)
	}
	trustedProxies = nets
	return nil
}

func trusted(ip string) bool {
	parsed := net.ParseIP(ip)
	for _, n := range trustedProxies {
		if parsed != nil && n.Contains(parsed) {
			return true
		}
	}
	return false
}

// callerAddress is the address a request came from: the peer, or, through
// trusted proxies, the nearest address in X-Forwarded-For they did not add.
func callerAddress(req *http.Request) string {
	from := req.RemoteAddr
	if host, _, err := net.SplitHostPort(from); err == nil {
		from = host
	}
	if !trusted(from) {
		return from
	}
	hops := strings.Split(req.Header.Get("X-Forwarded-For"), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if hop == "" {
			continue
		}
		from = hop
		if !trusted(hop) {
			return hop
		}
	}
	return from
}

func serviceKeyCheck(req *http.Request, res http.ResponseWriter, token string) bool {
	if serviceKeys == nil || actingUsers == nil || portalTrust == nil {
		bcode.ReturnHTTPError(req, res, bcode.ErrServiceKeyInvalid)
		return false
	}
	key, err := serviceKeys.VerifyServiceKey(req.Context(), token, callerAddress(req))
	if err != nil {
		bcode.ReturnHTTPError(req, res, err)
		return false
	}
	switch key.Scope {
	case model.ServiceKeyScopePersonal:
		return limitedKeyCheck(req, res, key, key.Creator)
	case model.ServiceKeyScopeService:
		return limitedKeyCheck(req, res, key, key.Account)
	}
	identity, actAs := req.Header.Get(IdentityHeader), req.Header.Get(ActAsHeader)
	if identity == "" && actAs == "" && keyOnly(req) {
		*req = *req.WithContext(context.WithValue(req.Context(), &apis.CtxKeyServiceKey, key.ID))
		return true
	}
	if job := req.Header.Get(JobHeader); job != "" {
		*req = *req.WithContext(service.WithJobToken(req.Context(), job))
	}
	// The user is made here, with no roles the first time, so every check
	// after this one finds them as it would a signed-in user.
	var user *model.User
	var ceiling string
	switch {
	case identity != "":
		user, ceiling, err = portalTrust.Identify(req.Context(), identity, key.ID)
	case actAs != "" && portalTrust.AllowsNames(req.Context()):
		user, err = actingUsers.GetOrCreateActingUser(req.Context(), actAs)
	case actAs != "":
		err = bcode.ErrIdentityRequired
	default:
		err = bcode.ErrActAsRequired
	}
	if err != nil {
		bcode.ReturnHTTPError(req, res, err)
		return false
	}
	actAs = user.Name
	if user.Disabled {
		bcode.ReturnHTTPError(req, res, bcode.ErrUserDisabled)
		return false
	}
	ctx := req.Context()
	if groups := req.Header.Get(service.GroupsHeader); identity != "" && groups != "" {
		if err := portalTrust.TakeGroups(ctx, user, groups, key.ID); err != nil {
			bcode.ReturnHTTPError(req, res, err)
			return false
		}
	}
	if token := req.Header.Get(service.KeyLimitHeader); token != "" {
		sets, rules, err := portalTrust.KeyLimit(ctx, token, key.ID)
		if err != nil {
			bcode.ReturnHTTPError(req, res, err)
			return false
		}
		ctx = service.WithKeyLimit(ctx, sets, rules)
	}
	klog.Infof("service key %s acts as %q: %s %s", key.ID, actAs, req.Method, req.URL.Path)
	ctx = context.WithValue(ctx, &apis.CtxKeyUser, actAs)
	ctx = context.WithValue(ctx, &apis.CtxKeyServiceKey, key.ID)
	if ceiling != "" {
		ctx = service.WithPortalCeiling(ctx, ceiling)
	}
	if req.Header.Get(service.BackgroundHeader) == "true" {
		ctx = service.WithBackground(ctx)
	}
	*req = *req.WithContext(ctx)
	return true
}

// limitedKeyCheck lets a personal or service key call as user (its maker, or
// its service account), held to its permission sets and its maker's rights, so that what it may see
// and change is what user's roles and one of its sets both allow, on this
// VelaUX or, through a Global Portal, on the hubs its labels allow.
func limitedKeyCheck(req *http.Request, res http.ResponseWriter, key *model.ServiceKey, user string) bool {
	klog.Infof("service key %s (%s) acts as %q: %s %s", key.ID, key.Scope, user, req.Method, req.URL.Path)
	ctx := service.WithHubLabels(service.WithKeyLimit(req.Context(), key.Permissions, key.Rules), key.HubLabels)
	ctx = service.WithKeyCreator(ctx, key.Creator)
	ctx = context.WithValue(ctx, &apis.CtxKeyUser, user)
	ctx = context.WithValue(ctx, &apis.CtxKeyServiceKey, key.ID)
	*req = *req.WithContext(ctx)
	return true
}

// AuthTokenCheck Parse the token from the request
func AuthTokenCheck(req *http.Request, res http.ResponseWriter, chain *utils.FilterChain) {
	if authTokenCheck(req, res) {
		chain.ProcessFilter(req, res)
	}
}

// AuthUserCheck Checking the login user
func AuthUserCheck(userService service.UserService) func(req *http.Request, res http.ResponseWriter, chain *utils.FilterChain) {
	return func(req *http.Request, res http.ResponseWriter, chain *utils.FilterChain) {
		// get login user info
		if _, ok := req.Context().Value(&apis.CtxKeyUserModel).(*model.User); ok {
			chain.ProcessFilter(req, res)
			return
		}
		userName, ok := req.Context().Value(&apis.CtxKeyUser).(string)
		if !ok {
			bcode.ReturnHTTPError(req, res, bcode.ErrUnauthorized)
			return
		}
		user, err := userService.GetUser(req.Context(), userName)
		if err != nil {
			bcode.ReturnHTTPError(req, res, bcode.ErrUnauthorized)
			return
		}
		if user.Disabled {
			bcode.ReturnHTTPError(req, res, bcode.ErrUserDisabled)
			return
		}
		req = req.WithContext(context.WithValue(req.Context(), &apis.CtxKeyUserModel, user))
		chain.ProcessFilter(req, res)
	}
}

func (c *authentication) login(req *restful.Request, res *restful.Response) {
	var loginReq apis.LoginRequest
	if err := req.ReadEntity(&loginReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if !signInAllowed(req.Request, res.ResponseWriter, loginReq.Username) {
		return
	}
	base, err := c.AuthenticationService.Login(req.Request.Context(), loginReq)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(base); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (c *authentication) getDexConfig(req *restful.Request, res *restful.Response) {
	base, err := c.AuthenticationService.GetDexConfig(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(base); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (c *authentication) refreshToken(req *restful.Request, res *restful.Response) {
	base, err := c.AuthenticationService.RefreshToken(req.Request.Context(), req.HeaderParameter("RefreshToken"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(base); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (c *authentication) getLoginType(req *restful.Request, res *restful.Response) {
	base, err := c.AuthenticationService.GetLoginType(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(base); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (c *authentication) getLoginUserInfo(req *restful.Request, res *restful.Response) {
	info, err := c.UserService.DetailLoginUserInfo(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(info); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (c *authentication) adminConfigured(req *restful.Request, res *restful.Response) {
	info, err := c.UserService.AdminConfigured(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(info); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (c *authentication) configureAdmin(req *restful.Request, res *restful.Response) {
	// check if admin is configured
	var reqBody apis.InitAdminRequest
	if err := req.ReadEntity(&reqBody); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&reqBody); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := c.UserService.InitAdmin(req.Request.Context(), reqBody)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err = res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (c *authentication) logout(req *restful.Request, res *restful.Response) {
	userName, ok := req.Request.Context().Value(&apis.CtxKeyUser).(string)
	if !ok {
		bcode.ReturnError(req, res, bcode.ErrUnauthorized)
		return
	}
	if err := c.AuthenticationService.Logout(req.Request.Context(), userName); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	http.SetCookie(res.ResponseWriter, &http.Cookie{Name: viewTokenCookie, Path: viewPrefix, MaxAge: -1, HttpOnly: true})
	if err := res.WriteEntity(apis.EmptyResponse{}); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}
