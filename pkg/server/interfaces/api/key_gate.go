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
	"github.com/emicklei/go-restful/v3"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// KeyReachesOnlyChecked lets a call made with a key reach a route's handler
// only once a permission check has allowed it, so a route without a check is
// shut to keys. It wraps the handler, which runs after every filter.
func KeyReachesOnlyChecked(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
	target := chain.Target
	chain.Target = func(req *restful.Request, res *restful.Response) {
		if limit := service.KeyLimitFrom(req.Request.Context()); limit != nil && !limit.Passed() {
			bcode.ReturnError(req, res, bcode.ErrServiceKeyAction)
			return
		}
		target(req, res)
	}
	chain.ProcessFilter(req, res)
}

// KeyMayList checks a call made with a key to a list that filters by the
// account's projects itself: one of the key's sets must allow listing
// resource, in the project the query names or in every project. A call
// without a key goes straight on.
func KeyMayList(rbac service.RBACService, resource string) restful.FilterFunction {
	return func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		limit := service.KeyLimitFrom(req.Request.Context())
		if limit == nil {
			chain.ProcessFilter(req, res)
			return
		}
		ok, err := rbac.KeyMayList(req.Request.Context(), resource, req.QueryParameter("project"))
		if err != nil {
			bcode.ReturnError(req, res, err)
			return
		}
		if !ok {
			bcode.ReturnError(req, res, bcode.ErrServiceKeyAction)
			return
		}
		limit.Pass()
		chain.ProcessFilter(req, res)
	}
}
