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
package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// HubRoutePrefix is where a portal serves each hub: /hubs/<hub>/...
const HubRoutePrefix = "/hubs/"

// forwardedPrefixes are the paths under /hubs/<hub> that are the hub's own
// server; every other path is a page, which the portal's UI renders.
var forwardedPrefixes = []string{"/api/", "/proxy/plugins/", "/public/plugins/"}

// HubPath splits a portal path into the hub it names and the path on that
// hub, and says whether the hub's server answers it.
func HubPath(path string) (hub, rest string, forwarded bool) {
	trimmed := strings.TrimPrefix(path, HubRoutePrefix)
	hub, rest, _ = strings.Cut(trimmed, "/")
	rest = "/" + rest
	for _, p := range forwardedPrefixes {
		if strings.HasPrefix(rest, p) {
			return hub, rest, true
		}
	}
	return hub, rest, false
}

// hubForwarder sends a portal user's calls to a hub, as that user, with the
// hub's service key.
type hubForwarder struct {
	hubs     service.HubService
	identity service.PortalIdentityService
}

// NewHubForwarder forwards /hubs/<hub>/... to the hubs a portal serves,
// proving to each who the call is for with identity.
func NewHubForwarder(hubs service.HubService, identity service.PortalIdentityService) http.Handler {
	return &hubForwarder{hubs: hubs, identity: identity}
}

func (f *hubForwarder) ServeHTTP(res http.ResponseWriter, req *http.Request) {
	name, rest, _ := HubPath(req.URL.Path)
	// Plugin files are public on a hub, as they are on the portal.
	public := strings.HasPrefix(rest, "/public/plugins/")
	var user string
	if !public {
		if !authTokenCheck(req, res) {
			return
		}
		user, _ = req.Context().Value(&apis.CtxKeyUser).(string)
	}
	hub, key, err := f.hubs.HubConnection(req.Context(), name)
	if err != nil {
		bcode.ReturnHTTPError(req, res, err)
		return
	}
	var proof, limit, groups string
	if !public {
		if err := f.hubs.ClosedTo(req.Context(), name, user); err != nil {
			bcode.ReturnHTTPError(req, res, err)
			return
		}
		if proof, err = f.identity.IdentityFor(req.Context(), user, service.KeyID(key)); err != nil {
			bcode.ReturnHTTPError(req, res, err)
			return
		}
		if groups, err = f.identity.GroupsFor(req.Context(), user, service.KeyID(key)); err != nil {
			bcode.ReturnHTTPError(req, res, err)
			return
		}
		if l := service.KeyLimitFrom(req.Context()); l != nil {
			if !l.ReachesHubs() {
				bcode.ReturnHTTPError(req, res, bcode.ErrServiceKeyAction)
				return
			}
			if limit, err = f.identity.LimitFor(req.Context(), l.Sets, l.Rules, service.KeyID(key)); err != nil {
				bcode.ReturnHTTPError(req, res, err)
				return
			}
		}
	}
	target, err := url.Parse(hub.URL)
	if err != nil {
		bcode.ReturnHTTPError(req, res, bcode.ErrHubURLInvalid)
		return
	}
	transport, err := service.HubTransport(hub)
	if err != nil {
		bcode.ReturnHTTPError(req, res, err)
		return
	}
	if !public {
		klog.Infof("portal forwards %s %s to hub %s as %q", req.Method, rest, name, user)
	}
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.URL.Path, r.Out.URL.RawPath = rest, ""
			r.Out.Header.Del("Authorization")
			r.Out.Header.Del(ActAsHeader)
			r.Out.Header.Del(IdentityHeader)
			r.Out.Header.Del(JobHeader)
			r.Out.Header.Del(service.BackgroundHeader)
			r.Out.Header.Del(service.KeyLimitHeader)
			r.Out.Header.Del(service.GroupsHeader)
			r.Out.Header.Del("Cookie")
			if !public {
				r.Out.Header.Set("Authorization", "Bearer "+key)
				r.Out.Header.Set(IdentityHeader, proof)
				if limit != "" {
					r.Out.Header.Set(service.KeyLimitHeader, limit)
				}
				if groups != "" {
					r.Out.Header.Set(service.GroupsHeader, groups)
				}
				if job := service.JobTokenFrom(req.Context()); job != "" {
					r.Out.Header.Set(JobHeader, job)
				}
			}
		},
		ModifyResponse: func(r *http.Response) error {
			r.Header.Del("Set-Cookie")
			if r.StatusCode == http.StatusForbidden && refusedForGroups(r) {
				f.hubs.HubRefusedGroups(name)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			klog.Warningf("hub %s unreachable: %s", name, err)
			bcode.ReturnHTTPError(r, w, bcode.ErrHubUnreachable)
		},
	}
	proxy.ServeHTTP(res, req)
}

// refusedForGroups is whether a hub's refusal is for the user's groups,
// leaving the body to be read again.
func refusedForGroups(r *http.Response) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(body), r.Body), r.Body}
	var b bcode.Bcode
	return err == nil && json.Unmarshal(body, &b) == nil && b.BusinessCode == bcode.ErrIdentityGroups.BusinessCode
}
