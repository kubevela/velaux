/*
Copyright 2021 The KubeVela Authors.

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

	"github.com/stretchr/testify/assert"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	velacache "github.com/oam-dev/kubevela/pkg/cache"
)

func TestUsageCountsACrateTypeAsItsDefinition(t *testing.T) {
	app := &v1beta1.Application{Spec: v1beta1.ApplicationSpec{Components: []common.ApplicationComponent{
		{Name: "a", Type: "kserve/v1alpha1/inference-service", Traits: []common.ApplicationTrait{{Type: "kserve/v1alpha1/autoscale@v2"}}},
		{Name: "b", Type: "kserve/v1alpha1/inference-service@v3"},
		{Name: "c", Type: "webservice"},
	}}}
	assert.Equal(t, 2, usageInApp(app, velacache.UsageComponent, "kserve-v1alpha1-inference-service"))
	assert.Equal(t, 1, usageInApp(app, velacache.UsageTrait, "kserve-v1alpha1-autoscale"))
	assert.Equal(t, 1, usageInApp(app, velacache.UsageComponent, "webservice"))
}
