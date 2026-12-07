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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"

	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// Every test here reads bodies as the server does once it has started.
func init() {
	ReadJSONBodies()
}

func TestABodyThatIsNotJSONForTheCallIsABadRequest(t *testing.T) {
	type body struct {
		Name string `json:"name"`
	}
	ws := new(restful.WebService).Produces(restful.MIME_JSON)
	ws.Route(ws.POST("/things").Consumes(restful.MIME_JSON).To(func(req *restful.Request, res *restful.Response) {
		var b body
		if err := req.ReadEntity(&b); err != nil {
			bcode.ReturnError(req, res, err)
			return
		}
		res.WriteHeader(http.StatusOK)
	}))
	c := restful.NewContainer()
	c.Add(ws)

	for in, want := range map[string]int{
		`{"name":"shop"}`: http.StatusOK,
		`{"name":`:        http.StatusBadRequest,
		`not json`:        http.StatusBadRequest,
		`{"name":5}`:      http.StatusBadRequest,
		``:                http.StatusBadRequest,
	} {
		req := httptest.NewRequest(http.MethodPost, "/things", strings.NewReader(in))
		req.Header.Set("Content-Type", restful.MIME_JSON)
		rec := httptest.NewRecorder()
		c.ServeHTTP(rec, req)
		assert.Equal(t, want, rec.Code, "body %q", in)
	}
}
