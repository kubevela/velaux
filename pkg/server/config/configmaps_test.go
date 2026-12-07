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
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
)

func TestTheRBACConfigMapIsVelauxRBACCMUnlessNamed(t *testing.T) {
	for args, want := range map[string]string{"": "velaux-rbac-cm", "--rbac-configmap=velaux-portal-rbac-cm": "velaux-portal-rbac-cm"} {
		cfg := NewConfig()
		fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
		cfg.AddFlags(fs, NewConfig())
		var parsed []string
		if args != "" {
			parsed = []string{args}
		}
		assert.NoError(t, fs.Parse(parsed))
		assert.Equal(t, want, cfg.RBACConfigMap, args)
	}
}

func TestTheBrandingConfigMapIsVelauxConfigurationUnlessNamed(t *testing.T) {
	for args, want := range map[string]string{"": "velaux-configuration", "--customisation-configmap=velaux-portal-configuration": "velaux-portal-configuration"} {
		cfg := NewConfig()
		fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
		cfg.AddFlags(fs, NewConfig())
		var parsed []string
		if args != "" {
			parsed = []string{args}
		}
		assert.NoError(t, fs.Parse(parsed))
		assert.Equal(t, want, cfg.CustomisationConfigMap, args)
	}
}
