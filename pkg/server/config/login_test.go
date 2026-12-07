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

package config

import (
	"strings"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
)

func TestTheSignInFlagsSetTheLoginMode(t *testing.T) {
	for _, c := range []struct{ args, mode, err string }{
		{"", "", ""},
		{"--sso=false", LoginLocal, ""},
		{"--sso --public-url=https://velaux.example.com", LoginDex, ""},
		{"--sso --disable-password-login --public-url=https://velaux.example.com", LoginSSOOnly, ""},
		{"--sso", "", "--public-url"},
		{"--disable-password-login", "", "needs --sso"},
		{"--sso=false --disable-password-login", "", "needs --sso"},
	} {
		cfg := NewConfig()
		fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
		cfg.AddFlags(fs, NewConfig())
		var args []string
		if c.args != "" {
			args = strings.Fields(c.args)
		}
		assert.NoError(t, fs.Parse(args), c.args)
		errs := cfg.Validate()
		if c.err != "" {
			if assert.Len(t, errs, 1, c.args) {
				assert.Contains(t, errs[0].Error(), c.err, c.args)
			}
			continue
		}
		assert.Empty(t, errs, c.args)
		assert.Equal(t, c.mode, cfg.LoginMode(), c.args)
	}
}
