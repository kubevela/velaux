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
	"bytes"
	"context"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/klog/v2"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// logged is what klog writes while fn runs.
func logged(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	klog.LogToStderr(false)
	klog.SetOutput(&buf)
	defer func() {
		klog.SetOutput(nil)
		klog.LogToStderr(true)
	}()
	fn()
	klog.Flush()
	return buf.String()
}

func TestAHubLogsTheIssuerItDoesNotTrust(t *testing.T) {
	hub := trustSvc(t, apisv1.PortalTrust{Issuer: "https://dex.example.com", Audience: "velaux-portal"})
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"https://elsewhere.example.com","email":"kilgore@example.com"}`))
	token := "eyJhbGciOiJSUzI1NiJ9." + claims + ".c2ln"
	var err error
	out := logged(t, func() { _, _, err = hub.Identify(context.Background(), token, "key1") })
	assert.Equal(t, bcode.ErrIdentityInvalid, err)
	assert.Contains(t, out, "https://elsewhere.example.com", "the issuer it refused")
	assert.Contains(t, out, "https://dex.example.com", "and the one it trusts")

	out = logged(t, func() { _, _, err = hub.Identify(context.Background(), "not-a-token", "key1") })
	assert.Equal(t, bcode.ErrIdentityInvalid, err)
	assert.Contains(t, out, "names no issuer")
}
