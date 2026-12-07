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

	"github.com/emicklei/go-restful/v3"
)

// jsonBody reads a JSON request body as go-restful does, answering a body
// that is not JSON, or does not fit the call, as the caller's mistake.
type jsonBody struct {
	restful.EntityReaderWriter
}

func (j jsonBody) Read(req *restful.Request, v interface{}) error {
	if err := j.EntityReaderWriter.Read(req, v); err != nil {
		return restful.NewError(http.StatusBadRequest, "the request body is not valid JSON for this call: "+err.Error())
	}
	return nil
}

// ReadJSONBodies makes every route answer 400 for a JSON body it cannot read.
// go-restful keeps its entity readers in one process-wide registry, so this
// is set once, as the server starts.
func ReadJSONBodies() {
	restful.RegisterEntityAccessor(restful.MIME_JSON, jsonBody{restful.NewEntityAccessorJSON(restful.MIME_JSON)})
}
