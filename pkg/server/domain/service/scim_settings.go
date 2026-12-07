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
	"context"
	"slices"
	"strings"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func (s *scimServiceImpl) Settings(ctx context.Context) (model.ScimSettings, error) {
	info, err := s.SystemInfoService.Get(ctx)
	if err != nil {
		return model.ScimSettings{}, err
	}
	return info.Scim, nil
}

func (s *scimServiceImpl) GetSettings(ctx context.Context) (*apisv1.ScimSettingsResponse, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	users, err := s.users(ctx)
	if err != nil {
		return nil, err
	}
	held := map[string]int{}
	for _, f := range model.ScimFields {
		for _, u := range users {
			if *u.PersonalDetail(f) != "" {
				held[f]++
			}
		}
	}
	fields := append([]string{}, set.Fields...)
	return &apisv1.ScimSettingsResponse{
		ScimSettings: apisv1.ScimSettings{StoreDetails: set.StoreDetails, Fields: fields, OnDelete: set.Deletes()},
		Held:         held,
	}, nil
}

// UpdateSettings saves the settings, then erases every personal detail they
// no longer let SCIM keep, from every user.
func (s *scimServiceImpl) UpdateSettings(ctx context.Context, in apisv1.ScimSettings) (*apisv1.ScimSettingsResponse, error) {
	ctx, release, turnErr := s.turn(ctx)
	if turnErr != nil {
		return nil, turnErr
	}
	defer release()
	next := model.ScimSettings{StoreDetails: in.StoreDetails, OnDelete: in.OnDelete}
	for _, f := range in.Fields {
		if !slices.Contains(model.ScimFields, f) {
			return nil, bcode.ErrScimSettingsInvalid
		}
	}
	for _, f := range model.ScimFields {
		if slices.Contains(in.Fields, f) {
			next.Fields = append(next.Fields, f)
		}
	}
	if next.OnDelete != "" && !slices.Contains([]string{model.ScimOnDeleteKeep, model.ScimOnDeleteClear, model.ScimOnDeleteMask}, next.OnDelete) {
		return nil, bcode.ErrScimSettingsInvalid
	}
	info, err := s.SystemInfoService.Get(ctx)
	if err != nil {
		return nil, err
	}
	info.Scim = next
	if err := s.Store.Put(ctx, info); err != nil {
		return nil, err
	}
	users, err := s.users(ctx)
	if err != nil {
		return nil, err
	}
	erased := map[string]int{}
	for _, u := range users {
		changed := false
		for _, f := range model.ScimFields {
			if v := u.PersonalDetail(f); *v != "" && !next.Stores(f) {
				*v = ""
				erased[f]++
				changed = true
			}
		}
		if changed {
			if err := s.Store.Put(ctx, u); err != nil {
				return nil, err
			}
		}
	}
	if len(erased) > 0 {
		klog.Infof("SCIM settings changed: erased %v", erased)
	}
	out, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if len(erased) > 0 {
		out.Erased = erased
	}
	return out, nil
}

// clearPersonalDetails erases every personal detail SCIM kept of u.
func clearPersonalDetails(u *model.User) {
	for _, f := range model.ScimFields {
		*u.PersonalDetail(f) = ""
	}
}

// maskName keeps the first letter of each word: K*** T***.
func maskName(name string) string {
	words := strings.Fields(name)
	for i, w := range words {
		words[i] = string([]rune(w)[:1]) + "***"
	}
	return strings.Join(words, " ")
}

// maskEmail keeps the first letter and the domain: k***@example.com.
func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return maskName(email)
	}
	return string([]rune(email[:at])[:1]) + "***" + email[at:]
}
