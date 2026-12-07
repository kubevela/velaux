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
)

// Minting a join token reads no body, so a script need not say what it sends.
func TestAJoinTokenIsMintedWhateverTheBody(t *testing.T) {
	ws := (&hub{RbacService: &permRecorder{}}).GetWebServiceRoute()
	for name, req := range map[string]*http.Request{
		"curl -d '{}'": func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, versionPrefix+"/hubs/join_tokens", strings.NewReader("{}"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			return r
		}(),
		"no body":   httptest.NewRequest(http.MethodPost, versionPrefix+"/hubs/join_tokens", nil),
		"JSON body": withJSON(httptest.NewRequest(http.MethodPost, versionPrefix+"/hubs/join_tokens", strings.NewReader("{}"))),
	} {
		_, route, err := restful.CurlyRouter{}.SelectRoute([]*restful.WebService{ws}, req)
		if assert.NoError(t, err, name) {
			assert.Equal(t, versionPrefix+"/hubs/join_tokens", route.Path, name)
		}
	}

	form := httptest.NewRequest(http.MethodPost, versionPrefix+"/hubs", strings.NewReader("{}"))
	form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, _, err := restful.CurlyRouter{}.SelectRoute([]*restful.WebService{ws}, form)
	assert.Error(t, err, "a route that reads a body still asks for JSON")
}

func withJSON(r *http.Request) *http.Request {
	r.Header.Set("Content-Type", restful.MIME_JSON)
	return r
}
