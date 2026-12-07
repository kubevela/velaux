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
	"strings"

	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// upgradeCheckOf reads an upgrade refused for want of acknowledgement as data.
func upgradeCheckOf(err error) (*apis.AddonUpgradeCheck, bool) {
	var unacked *pkgaddon.UpgradeNeedsAcknowledgementError
	if !errors.As(err, &unacked) {
		return nil, false
	}
	check := &apis.AddonUpgradeCheck{From: unacked.From, To: unacked.To}
	for _, b := range unacked.Boundaries {
		check.Boundaries = append(check.Boundaries, apis.AddonUpgradeBoundary{Name: b.Name, From: b.From, To: b.To, Message: b.Message})
	}
	for _, d := range unacked.Definitions {
		def := apis.AddonUpgradeDefinition{Name: d.DisplayName(), Kind: d.Kind}
		for _, app := range d.UsedBy {
			def.UsedBy = append(def.UsedBy, app.String())
		}
		check.Definitions = append(check.Definitions, def)
	}
	return check, true
}

// enableError is an enable or upgrade's error as VelaUX reports it.
func enableError(err error) error {
	if check, ok := upgradeCheckOf(err); ok {
		names := make([]string, 0, len(check.Boundaries))
		for _, b := range check.Boundaries {
			names = append(names, fmt.Sprintf("%s (%s)", b.Name, b.Message))
		}
		return bcode.ErrAddonUpgradeNeedsAcknowledgement.SetMessage(fmt.Sprintf(
			"upgrading from %s to %s crosses %s; review the upgrade in the addon's plan and accept it", check.From, check.To, strings.Join(names, ", ")))
	}
	if strings.Contains(err.Error(), "specified version") {
		return bcode.ErrAddonInvalidVersion.SetMessage(err.Error())
	}
	if errors.As(err, &pkgaddon.VersionUnMatchError{}) {
		return bcode.ErrAddonSystemVersionMismatch.SetMessage(err.Error())
	}
	return err
}
