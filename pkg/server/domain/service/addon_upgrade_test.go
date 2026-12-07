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
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	k8stypes "k8s.io/apimachinery/pkg/types"

	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func unacknowledged() *pkgaddon.UpgradeNeedsAcknowledgementError {
	return &pkgaddon.UpgradeNeedsAcknowledgementError{
		Addon: "kserve", From: "0.15.0", To: "0.16.0",
		Boundaries: []pkgaddon.BreakingBoundary{{Name: "v1beta1-removed", From: "0.15.0", To: "0.16.0", Message: "InferenceService v1beta1 is gone"}},
		Definitions: []pkgaddon.DeprecatedDefinition{{
			DefinitionRef: pkgaddon.DefinitionRef{Kind: "ComponentDefinition", Name: "kserve-v1beta1-inference-service"},
			Type:          "kserve/v1beta1/inference-service",
			UsedBy:        []k8stypes.NamespacedName{{Namespace: "ml", Name: "iris"}},
		}},
	}
}

func TestAnUpgradeToAcknowledgeIsReportedAsData(t *testing.T) {
	got, ok := upgradeCheckOf(fmt.Errorf("enable: %w", unacknowledged()))
	assert.True(t, ok)
	assert.Equal(t, &apis.AddonUpgradeCheck{
		From: "0.15.0", To: "0.16.0",
		Boundaries:  []apis.AddonUpgradeBoundary{{Name: "v1beta1-removed", From: "0.15.0", To: "0.16.0", Message: "InferenceService v1beta1 is gone"}},
		Definitions: []apis.AddonUpgradeDefinition{{Name: "kserve/v1beta1/inference-service", Kind: "ComponentDefinition", UsedBy: []string{"ml/iris"}}},
	}, got)

	_, ok = upgradeCheckOf(errors.New("anything else"))
	assert.False(t, ok)
}

func TestAnEnableThatNeedsAcknowledgingSaysSoInVelaUXTerms(t *testing.T) {
	err := enableError(fmt.Errorf("enable: %w", unacknowledged()))
	var b *bcode.Bcode
	assert.True(t, errors.As(err, &b))
	assert.Equal(t, bcode.ErrAddonUpgradeNeedsAcknowledgement.BusinessCode, b.BusinessCode)
	assert.Contains(t, b.Message, "v1beta1-removed")
	assert.NotContains(t, b.Message, "--acknowledge", "a VelaUX user has no flag to pass")
}
