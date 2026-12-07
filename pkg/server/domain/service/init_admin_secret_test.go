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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// defaultProjectRecorder stands in for the services the first admin's
// default project, target and env are made with.
type defaultProjectRecorder struct {
	ProjectService
	TargetService
	EnvService
	made []string
}

func (d *defaultProjectRecorder) CreateProject(_ context.Context, req apisv1.CreateProjectRequest) (*apisv1.ProjectBase, error) {
	d.made = append(d.made, "project "+req.Name+" owned by "+req.Owner)
	return &apisv1.ProjectBase{Name: req.Name}, nil
}

func (d *defaultProjectRecorder) CreateTarget(_ context.Context, req apisv1.CreateTargetRequest) (*apisv1.DetailTargetResponse, error) {
	d.made = append(d.made, "target "+req.Name)
	return &apisv1.DetailTargetResponse{}, nil
}

func (d *defaultProjectRecorder) CreateEnv(_ context.Context, req apisv1.CreateEnvRequest) (*apisv1.Env, error) {
	d.made = append(d.made, "env "+req.Name)
	return &apisv1.Env{Name: req.Name}, nil
}

func (s *signIns) withInitAdminSecret(secret string) *defaultProjectRecorder {
	d := &defaultProjectRecorder{}
	s.users.initAdminSecret = secret
	s.users.ProjectService, s.users.TargetService, s.users.EnvService = d, d, d
	return d
}

func (s *signIns) addSecret(t *testing.T, name string, data map[string]string) {
	t.Helper()
	require.NoError(t, s.cli.Create(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: name}, Data: bytesOf(data)}))
}

// bytesOf is data as a Secret holds it.
func bytesOf(data map[string]string) map[string][]byte {
	out := map[string][]byte{}
	for k, v := range data {
		out[k] = []byte(v)
	}
	return out
}

func (s *signIns) initClosed(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	configured, err := s.users.AdminConfigured(ctx)
	require.NoError(t, err)
	assert.True(t, configured.Configured, "the first visitor is not offered the admin account")
	_, err = s.users.InitAdmin(ctx, apisv1.InitAdminRequest{Name: "flannan", Password: "password1", Email: "m@example.com"})
	assert.Equal(t, bcode.ErrAdminAlreadyConfigured, err)
}

func TestTheFirstAdminComesFromASecret(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	made := s.withInitAdminSecret("vela-system/velaux-admin")
	s.addSecret(t, "velaux-admin", map[string]string{"username": "platform", "password": "Sup3rSecret", "email": "platform@example.com"})

	require.NoError(t, s.users.Init(ctx))
	u, err := s.users.GetUser(ctx, "platform")
	require.NoError(t, err)
	assert.Equal(t, []string{AdminRole}, u.UserRoles)
	assert.Equal(t, "platform@example.com", u.Email)
	assert.NoError(t, compareHashWithPassword(u.Password, "Sup3rSecret"))
	assert.Equal(t, []string{"project default owned by platform", "target default", "env default"}, made.made, "set up as the init page would")
	s.initClosed(t)

	require.NoError(t, s.cli.Update(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "velaux-admin"}, Data: bytesOf(map[string]string{"username": "platform", "password": "Changed99", "email": "platform@example.com"})}))
	require.NoError(t, s.users.Init(ctx), "a restart")
	u, err = s.users.GetUser(ctx, "platform")
	require.NoError(t, err)
	assert.NoError(t, compareHashWithPassword(u.Password, "Sup3rSecret"), "once users exist, the Secret is not read again")
}

func TestABrokenInitAdminSecretKeepsTheInitPageClosed(t *testing.T) {
	for name, data := range map[string]map[string]string{
		"missing":     nil,
		"no password": {"username": "platform", "email": "platform@example.com"},
		"weak":        {"username": "platform", "password": "short", "email": "platform@example.com"},
		"bad name":    {"username": "Platform Admin", "password": "Sup3rSecret", "email": "platform@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s := newSignIns(t)
			s.withInitAdminSecret("vela-system/velaux-admin")
			if data != nil {
				s.addSecret(t, "velaux-admin", data)
			}
			require.NoError(t, s.users.Init(ctx), "VelaUX still starts")
			users, err := s.store.List(ctx, &model.User{}, nil)
			require.NoError(t, err)
			assert.Empty(t, users)
			s.initClosed(t)
		})
	}
}

func TestWithoutAnInitAdminSecretTheFirstVisitorSetsUpTheAdmin(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	require.NoError(t, s.users.Init(ctx))
	configured, err := s.users.AdminConfigured(ctx)
	require.NoError(t, err)
	assert.False(t, configured.Configured)
}
