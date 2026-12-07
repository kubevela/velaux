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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// installedCreator is the creator of every grant the install makes.
const installedCreator = "install"

// installedGrantPrefix starts the ID of every grant the install makes; a grant
// made by hand has a hex ID, so never one of these.
const installedGrantPrefix = "installed-"

// installedGrantID is the grant giving account set, as the install makes it.
func installedGrantID(account, set string) string {
	sum := sha256.Sum256([]byte(account + "\x00" + set))
	return installedGrantPrefix + hex.EncodeToString(sum[:12])
}

// ApplyInstalled leaves the installed integrations, accounts and grants as ins
// declares them. What was made here is never taken over: an integration or
// account of the same name is reported and the rest applied. A declared
// integration that cannot be applied is disabled, never left as it was.
func (s *tokenIntegrationServiceImpl) ApplyInstalled(ctx context.Context, ins []apisv1.TokenIntegration) error {
	var errs []error
	refused := map[string]bool{}
	refuse := func(name string, err error) {
		refused[name] = true
		errs = append(errs, fmt.Errorf("token integration %q: %w", name, err))
	}
	seen := map[string]int{}
	for _, in := range ins {
		seen[in.Name]++
	}
	for name, n := range seen {
		if n > 1 {
			refuse(name, fmt.Errorf("declared %d times", n))
		}
	}
	for _, in := range ins {
		if refused[in.Name] {
			continue
		}
		if stored, err := s.get(ctx, in.Name); err == nil && !stored.Installed {
			refuse(in.Name, errors.New("made here, not by the install"))
		}
	}

	usable := map[string]bool{}
	for _, in := range ins {
		if refused[in.Name] {
			continue
		}
		for _, r := range in.Rules {
			if _, done := usable[r.Account]; done {
				continue
			}
			err := s.installAccount(ctx, r.Account)
			usable[r.Account] = err == nil
			if err != nil {
				errs = append(errs, err)
			}
		}
	}

	sets := map[string]map[string]bool{}
	for i, in := range ins {
		if refused[in.Name] {
			continue
		}
		if !rulesUsable(in, usable) {
			refuse(in.Name, errors.New("a rule's account cannot be used"))
			continue
		}
		for j := range ins[i].Rules {
			if ins[i].Rules[j].ID == "" {
				ins[i].Rules[j].ID = fmt.Sprintf("r%d", j+1)
			}
		}
		if err := s.installIntegration(ctx, ins[i]); err != nil {
			refuse(in.Name, err)
			continue
		}
		for _, r := range in.Rules {
			if sets[r.Account] == nil {
				sets[r.Account] = map[string]bool{}
			}
			for _, p := range r.Permissions {
				sets[r.Account][KeySetFor(p)] = true
			}
		}
	}
	if err := s.installGrants(ctx, sets); err != nil {
		errs = append(errs, err)
	}

	settled, err := s.settleInstalled(ctx, seen, refused)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	errs = append(errs, settled...)
	if err := s.retireAccounts(ctx, sets); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// settleInstalled removes each installed integration seen does not declare,
// and disables each that was refused. It fails only when the integrations
// cannot be listed; what fails for one integration is among the errors.
func (s *tokenIntegrationServiceImpl) settleInstalled(ctx context.Context, seen map[string]int, refused map[string]bool) ([]error, error) {
	all, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, in := range all {
		switch {
		case !in.Installed:
		case seen[in.Name] == 0:
			if err := s.Store.Delete(ctx, &model.TokenIntegration{Name: in.Name}); err != nil {
				errs = append(errs, err)
				continue
			}
			s.forgetVerifier(in.Name)
			klog.Infof("token integration %s removed: the install no longer declares it", in.Name)
		case refused[in.Name] && !in.Disabled:
			in.Disabled = true
			if err := s.Store.Put(ctx, in); err != nil {
				errs = append(errs, err)
				continue
			}
			s.forgetVerifier(in.Name)
			klog.Warningf("token integration %s disabled: the install's declaration of it cannot be applied", in.Name)
		}
	}
	return errs, nil
}

func rulesUsable(in apisv1.TokenIntegration, usable map[string]bool) bool {
	for _, r := range in.Rules {
		if !usable[r.Account] {
			return false
		}
	}
	return true
}

// installAccount makes account as an installed service account, or enables
// it again when the install retired it; one made here is left alone, as is
// one an admin disabled.
func (s *tokenIntegrationServiceImpl) installAccount(ctx context.Context, account string) error {
	user := &model.User{Name: account}
	err := s.Store.Get(ctx, user)
	switch {
	case errors.Is(err, datastore.ErrRecordNotExist):
		user = &model.User{Name: account, Service: true, Installed: true, UserRoles: []string{}}
		if err := s.Store.Add(ctx, user); err != nil && !errors.Is(err, datastore.ErrRecordExist) {
			return err
		}
		klog.Infof("service account %s made for the install's token integrations", account)
		return nil
	case err != nil:
		return err
	case !user.Service:
		return fmt.Errorf("account %q is not a service account", account)
	case !user.Installed:
		return fmt.Errorf("service account %q was made here, not by the install", account)
	case user.RetiredByInstall:
		user.Disabled, user.RetiredByInstall = false, false
		if err := s.Store.Put(ctx, user); err != nil {
			return err
		}
		klog.Infof("service account %s enabled again: the install names it again", account)
	}
	return nil
}

// installGrants grants each account its sets on every project, and takes back
// any the install made that it no longer declares.
func (s *tokenIntegrationServiceImpl) installGrants(ctx context.Context, sets map[string]map[string]bool) error {
	want := map[string]*model.PermissionSetGrant{}
	for account, names := range sets {
		for set := range names {
			id := installedGrantID(account, set)
			want[id] = &model.PermissionSetGrant{ID: id, Set: set, SubjectKind: model.GrantToServiceAccount, SubjectName: account, Project: model.AllProjects, Creator: installedCreator}
		}
	}
	grants, err := listGrants(ctx, s.Store, "")
	if err != nil {
		return err
	}
	var errs []error
	for _, g := range grants {
		if !strings.HasPrefix(g.ID, installedGrantPrefix) {
			continue
		}
		if w, ok := want[g.ID]; ok && w.Set == g.Set && w.SubjectKind == g.SubjectKind && w.SubjectName == g.SubjectName && w.Project == g.Project {
			delete(want, g.ID)
			continue
		}
		if err := s.Store.Delete(ctx, &model.PermissionSetGrant{ID: g.ID}); err != nil {
			errs = append(errs, err)
		}
	}
	for _, g := range want {
		if err := s.Store.Add(ctx, g); err != nil && !errors.Is(err, datastore.ErrRecordExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// installIntegration makes or updates req as an installed integration; one
// made here is left alone.
func (s *tokenIntegrationServiceImpl) installIntegration(ctx context.Context, req apisv1.TokenIntegration) error {
	in, err := s.get(ctx, req.Name)
	switch {
	case err == nil && !in.Installed:
		return fmt.Errorf("%q was made here, not by the install", req.Name)
	case err == nil:
	case errors.Is(err, bcode.ErrTokenIntegrationNotFound):
		in = &model.TokenIntegration{Name: req.Name}
	default:
		return err
	}
	before, _ := json.Marshal(in)
	in.Installed = true
	if err := s.fill(ctx, in, req); err != nil {
		return err
	}
	if in.CreateTime.IsZero() {
		if err := s.Store.Add(ctx, in); err != nil && !errors.Is(err, datastore.ErrRecordExist) {
			return err
		}
		klog.Infof("token integration %s made by the install, for issuer %s", in.Name, in.Issuer)
		return nil
	}
	if after, _ := json.Marshal(in); bytes.Equal(before, after) {
		return nil
	}
	if err := s.Store.Put(ctx, in); err != nil {
		return err
	}
	s.forgetVerifier(in.Name)
	klog.Infof("token integration %s updated by the install", in.Name)
	return nil
}

// retireAccounts disables installed accounts the install no longer names,
// kept for what they did.
func (s *tokenIntegrationServiceImpl) retireAccounts(ctx context.Context, named map[string]map[string]bool) error {
	entities, err := s.Store.List(ctx, &model.User{}, nil)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entities {
		user := e.(*model.User)
		if !user.Installed || user.Disabled || named[user.Name] != nil {
			continue
		}
		user.Disabled, user.RetiredByInstall = true, true
		if err := s.Store.Put(ctx, user); err != nil {
			errs = append(errs, err)
			continue
		}
		klog.Infof("service account %s disabled: the install no longer names it", user.Name)
	}
	return errors.Join(errs...)
}
