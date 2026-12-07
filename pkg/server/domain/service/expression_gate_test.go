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
	"testing"

	"github.com/oam-dev/kubevela/pkg/features"
	utilfeature "k8s.io/apiserver/pkg/util/feature"
	featuregatetesting "k8s.io/component-base/featuregate/testing"
)

func TestExpressionsFollowTheControllersGate(t *testing.T) {
	cases := []struct {
		name       string
		flag, gate bool
		want       bool
	}{
		{name: "off when neither is on", want: false},
		{name: "on when the controller's gate is", gate: true, want: true},
		{name: "on when forced by the flag", flag: true, want: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableCelExpressions, c.gate)
			svc := &expressionServiceImpl{enabled: c.flag}
			if got := svc.on(); got != c.want {
				t.Fatalf("on() = %v, want %v", got, c.want)
			}
		})
	}
}
