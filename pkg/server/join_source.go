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
	"errors"
	"io/fs"
	"strings"

	"github.com/kubevela/velaux/pkg/server/config"
	"github.com/kubevela/velaux/pkg/server/domain/service"
)

// joinSource is where a hub's join reads its token and the portal's CA, each
// attempt: Secrets or files mounted from them, which the portal may write
// after the hub starts, else the flags and environment fixed at start.
type joinSource struct {
	cfg      config.JoinConfig
	getenv   func(string) string
	readFile func(string) ([]byte, error)
	// readSecret is a key of a Secret in vela-system, empty while the Secret
	// does not exist.
	readSecret func(name, key string) (string, error)
}

func (j joinSource) attempt() (service.JoinConfig, error) {
	c := j.cfg
	token := j.getenv(config.JoinTokenEnv)
	if c.TokenFile != "" {
		var err error
		if token, err = j.file(c.TokenFile); err != nil {
			return service.JoinConfig{}, err
		}
	}
	ca := firstOf(c.PortalCABundle, j.getenv(config.PortalCABundleEnv))
	if c.PortalCAFile != "" {
		fromFile, err := j.file(c.PortalCAFile)
		if err != nil {
			return service.JoinConfig{}, err
		}
		ca = firstOf(fromFile, ca)
	}
	if c.TokenSecret != "" {
		var err error
		if token, err = j.readSecret(c.TokenSecret, "token"); err != nil {
			return service.JoinConfig{}, err
		}
	}
	if c.PortalCASecret != "" {
		fromSecret, err := j.readSecret(c.PortalCASecret, "ca.crt")
		if err != nil {
			return service.JoinConfig{}, err
		}
		ca = firstOf(fromSecret, ca)
	}
	return service.JoinConfig{
		PortalURL: c.PortalURL, Token: strings.TrimSpace(token), Name: c.Name, Alias: c.Alias,
		URL: c.URL, Labels: c.Labels, CABundle: c.CABundle, AllowedFrom: c.AllowedFrom, PortalCABundle: ca,
	}, nil
}

// file is a mounted file's content, empty while the Secret behind it does
// not exist.
func (j joinSource) file(path string) (string, error) {
	b, err := j.readFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// retriesRefusals is whether a refused join is tried again: a token read
// from a Secret or file may be replaced by a fresh one.
func (j joinSource) retriesRefusals() bool {
	return j.cfg.TokenFile != "" || j.cfg.TokenSecret != ""
}
