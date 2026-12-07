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

package server

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/config"
)

func files(m map[string]string) func(string) ([]byte, error) {
	return func(p string) ([]byte, error) {
		if v, ok := m[p]; ok {
			return []byte(v), nil
		}
		return nil, fs.ErrNotExist
	}
}

func TestAJoinReadsItsTokenAndPortalCAFromFilesEachTime(t *testing.T) {
	m := map[string]string{}
	src := joinSource{
		cfg:      config.JoinConfig{PortalURL: "https://portal", Name: "local", URL: "https://hub", TokenFile: "/join/token", PortalCAFile: "/portal-ca/ca.crt"},
		getenv:   func(string) string { return "" },
		readFile: files(m),
	}
	cfg, err := src.attempt()
	require.NoError(t, err)
	assert.Empty(t, cfg.Token, "the portal has not written the token yet")
	assert.True(t, src.retriesRefusals(), "a token from a file may be renewed")

	m["/join/token"] = "vjt_1_s\n"
	m["/portal-ca/ca.crt"] = "-----BEGIN CERTIFICATE-----\n"
	cfg, err = src.attempt()
	require.NoError(t, err)
	assert.Equal(t, "vjt_1_s", cfg.Token)
	assert.Equal(t, "-----BEGIN CERTIFICATE-----\n", cfg.PortalCABundle)
	assert.Equal(t, "local", cfg.Name)
}

func TestAJoinTakesItsTokenFromTheEnvironmentWithoutAFile(t *testing.T) {
	src := joinSource{
		cfg: config.JoinConfig{PortalURL: "https://portal", PortalCABundle: "flag-ca"},
		getenv: func(k string) string {
			return map[string]string{config.JoinTokenEnv: "vjt_2_s", config.PortalCABundleEnv: "env-ca"}[k]
		},
		readFile: files(nil),
	}
	cfg, err := src.attempt()
	require.NoError(t, err)
	assert.Equal(t, "vjt_2_s", cfg.Token)
	assert.Equal(t, "flag-ca", cfg.PortalCABundle, "the flag over the environment")
	assert.False(t, src.retriesRefusals(), "a token fixed at start is refused for good")
}

func TestAJoinReadsItsTokenAndPortalCAFromSecretsEachTime(t *testing.T) {
	secrets := map[string]string{}
	src := joinSource{
		cfg:      config.JoinConfig{PortalURL: "https://portal", Name: "local", URL: "https://hub", TokenSecret: "velaux-local-hub-join", PortalCASecret: "velaux-portal-server-tls"},
		getenv:   func(string) string { return "" },
		readFile: files(nil),
		readSecret: func(name, key string) (string, error) {
			return secrets[name+"/"+key], nil
		},
	}
	cfg, err := src.attempt()
	require.NoError(t, err)
	assert.Empty(t, cfg.Token, "the portal has not been installed yet, so the hub starts without it")
	assert.True(t, src.retriesRefusals())

	secrets["velaux-local-hub-join/token"] = "vjt_3_s\n"
	secrets["velaux-portal-server-tls/ca.crt"] = "-----BEGIN CERTIFICATE-----\n"
	cfg, err = src.attempt()
	require.NoError(t, err)
	assert.Equal(t, "vjt_3_s", cfg.Token)
	assert.Equal(t, "-----BEGIN CERTIFICATE-----\n", cfg.PortalCABundle)
}
