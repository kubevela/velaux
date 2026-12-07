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
	"errors"
	"net/url"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const (
	registrySecretPrefix = "velaux-registry-"
	registryLabel        = "velaux.oam.dev/registry"
	registryUsername     = "username"
	registryPassword     = "password"
)

// ArtifactRegistryService is the OCI registries a portal watches for new
// versions, and the credentials it reads each with.
type ArtifactRegistryService interface {
	ListArtifactRegistries(ctx context.Context) (*apisv1.ListArtifactRegistriesResponse, error)
	CreateArtifactRegistry(ctx context.Context, req apisv1.CreateArtifactRegistryRequest) (*apisv1.ArtifactRegistry, error)
	UpdateArtifactRegistry(ctx context.Context, name string, req apisv1.UpdateArtifactRegistryRequest) (*apisv1.ArtifactRegistry, error)
	DeleteArtifactRegistry(ctx context.Context, name string) error
	// ArtifactRegistryConnection is what the portal reads a registry with.
	ArtifactRegistryConnection(ctx context.Context, name string) (*ArtifactRegistryConnection, error)
}

// ArtifactRegistryConnection is a registry's host, the path its repositories
// sit under, and its credentials.
type ArtifactRegistryConnection struct {
	Host      string
	Prefix    string
	Username  string
	Password  string
	PlainHTTP bool
	Insecure  bool
}

type artifactRegistryServiceImpl struct {
	Store      datastore.DataStore `inject:"datastore"`
	KubeClient client.Client       `inject:"kubeClient"`
	// Namespace holds each registry's credentials Secret: the portal's datastore namespace.
	Namespace string
}

// NewArtifactRegistryService keeps registries, their credentials in Secrets in namespace.
func NewArtifactRegistryService(namespace string) ArtifactRegistryService {
	return &artifactRegistryServiceImpl{Namespace: namespace}
}

// parseRegistryURL is an oci:// address's host and path; plain http only to this machine.
func parseRegistryURL(raw string, plainHTTP bool) (host, prefix string, err error) {
	u, perr := url.Parse(raw)
	if perr != nil || u.Scheme != "oci" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", "", bcode.ErrArtifactRegistryInvalid
	}
	if plainHTTP && !isLoopback(u.Hostname()) {
		return "", "", bcode.ErrArtifactRegistryInvalid
	}
	return u.Host, strings.Trim(u.Path, "/"), nil
}

func (s *artifactRegistryServiceImpl) ListArtifactRegistries(ctx context.Context) (*apisv1.ListArtifactRegistriesResponse, error) {
	entities, err := s.Store.List(ctx, &model.ArtifactRegistry{}, &datastore.ListOptions{SortBy: []datastore.SortOption{{Key: keyName, Order: datastore.SortOrderAscending}}})
	if err != nil {
		return nil, err
	}
	out := &apisv1.ListArtifactRegistriesResponse{Registries: []apisv1.ArtifactRegistry{}}
	for _, e := range entities {
		r := e.(*model.ArtifactRegistry)
		secret, err := s.secret(ctx, r.Name)
		if err != nil {
			return nil, err
		}
		out.Registries = append(out.Registries, registryDTO(r, secret))
	}
	return out, nil
}

func (s *artifactRegistryServiceImpl) CreateArtifactRegistry(ctx context.Context, req apisv1.CreateArtifactRegistryRequest) (*apisv1.ArtifactRegistry, error) {
	if len(validation.IsDNS1123Label(req.Name)) > 0 {
		return nil, bcode.ErrArtifactRegistryInvalid
	}
	if _, _, err := parseRegistryURL(req.URL, req.PlainHTTP); err != nil {
		return nil, err
	}
	r := &model.ArtifactRegistry{Name: req.Name, URL: req.URL, PlainHTTP: req.PlainHTTP, Insecure: req.Insecure}
	if err := s.Store.Add(ctx, r); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrArtifactRegistryExists
		}
		return nil, err
	}
	secret, err := s.putCredentials(ctx, r.Name, req.Username, req.Password)
	if err != nil {
		return nil, err
	}
	out := registryDTO(r, secret)
	return &out, nil
}

func (s *artifactRegistryServiceImpl) UpdateArtifactRegistry(ctx context.Context, name string, req apisv1.UpdateArtifactRegistryRequest) (*apisv1.ArtifactRegistry, error) {
	r, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	if _, _, err := parseRegistryURL(req.URL, req.PlainHTTP); err != nil {
		return nil, err
	}
	r.URL, r.PlainHTTP, r.Insecure = req.URL, req.PlainHTTP, req.Insecure
	if err := s.Store.Put(ctx, r); err != nil {
		return nil, err
	}
	secret, err := s.secret(ctx, name)
	if err != nil {
		return nil, err
	}
	switch {
	case req.ClearCredentials:
		secret, err = s.putCredentials(ctx, name, "", "")
	case req.Password != "":
		secret, err = s.putCredentials(ctx, name, req.Username, req.Password)
	}
	if err != nil {
		return nil, err
	}
	out := registryDTO(r, secret)
	return &out, nil
}

func (s *artifactRegistryServiceImpl) DeleteArtifactRegistry(ctx context.Context, name string) error {
	r, err := s.get(ctx, name)
	if err != nil {
		return err
	}
	watching, err := s.Store.Count(ctx, &model.ReleaseWatch{Registry: name}, nil)
	if err != nil {
		return err
	}
	if watching > 0 {
		return bcode.ErrArtifactRegistryInUse
	}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: s.Namespace, Name: registrySecretPrefix + name}}
	if err := s.KubeClient.Delete(ctx, secret); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return s.Store.Delete(ctx, r)
}

func (s *artifactRegistryServiceImpl) ArtifactRegistryConnection(ctx context.Context, name string) (*ArtifactRegistryConnection, error) {
	r, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	host, prefix, err := parseRegistryURL(r.URL, r.PlainHTTP)
	if err != nil {
		return nil, err
	}
	secret, err := s.secret(ctx, name)
	if err != nil {
		return nil, err
	}
	conn := &ArtifactRegistryConnection{Host: host, Prefix: prefix, PlainHTTP: r.PlainHTTP, Insecure: r.Insecure}
	if secret != nil {
		conn.Username, conn.Password = string(secret.Data[registryUsername]), string(secret.Data[registryPassword])
	}
	return conn, nil
}

func (s *artifactRegistryServiceImpl) get(ctx context.Context, name string) (*model.ArtifactRegistry, error) {
	r := &model.ArtifactRegistry{Name: name}
	if err := s.Store.Get(ctx, r); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrArtifactRegistryNotFound
		}
		return nil, err
	}
	return r, nil
}

// secret is a registry's credentials Secret; nil where it has none.
func (s *artifactRegistryServiceImpl) secret(ctx context.Context, name string) (*corev1.Secret, error) {
	var secret corev1.Secret
	err := s.KubeClient.Get(ctx, client.ObjectKey{Namespace: s.Namespace, Name: registrySecretPrefix + name}, &secret)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &secret, nil
}

// putCredentials keeps a registry's credentials; none removes its Secret.
func (s *artifactRegistryServiceImpl) putCredentials(ctx context.Context, name, username, password string) (*corev1.Secret, error) {
	existing, err := s.secret(ctx, name)
	if err != nil {
		return nil, err
	}
	if username == "" && password == "" {
		if existing != nil {
			if err := s.KubeClient.Delete(ctx, existing); err != nil && !apierrors.IsNotFound(err) {
				return nil, err
			}
		}
		return nil, nil
	}
	data := map[string][]byte{registryUsername: []byte(username), registryPassword: []byte(password)}
	if existing != nil {
		existing.Data = data
		return existing, s.KubeClient.Update(ctx, existing)
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: s.Namespace, Name: registrySecretPrefix + name, Labels: map[string]string{registryLabel: name}},
		Data:       data,
	}
	return secret, s.KubeClient.Create(ctx, secret)
}

func registryDTO(r *model.ArtifactRegistry, secret *corev1.Secret) apisv1.ArtifactRegistry {
	return apisv1.ArtifactRegistry{
		Name: r.Name, URL: r.URL, PlainHTTP: r.PlainHTTP, Insecure: r.Insecure,
		HasCredentials: secret != nil,
		CreateTime:     r.CreateTime, UpdateTime: r.UpdateTime,
	}
}
