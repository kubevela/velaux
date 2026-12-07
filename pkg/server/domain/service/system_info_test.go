/*
Copyright 2023 The KubeVela Authors.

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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	velatypes "github.com/oam-dev/kubevela/apis/types"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	v1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

var _ = Describe("Test target service functions", func() {
	var systemService *systemInfoServiceImpl

	BeforeEach(func() {
		ds, err := NewDatastore(datastore.Config{Type: "kubeapi", Database: "system-test-kubevela"})
		Expect(err).Should(BeNil())
		Expect(ds).ShouldNot(BeNil())
		systemService = &systemInfoServiceImpl{Store: ds, KubeClient: k8sClient}
	})

	It("Test UpdateSystemInfo", func() {
		hash, err := GeneratePasswordHash("Password1234")
		Expect(err).Should(BeNil())
		err = systemService.Store.Add(context.TODO(), &model.User{Name: "test-admin", Email: "test@email", Password: hash, UserRoles: []string{model.RoleAdmin}})
		Expect(err).Should(BeNil())
		s, err := systemService.UpdateSystemInfo(context.TODO(), v1.SystemInfoRequest{LoginType: "dex"})
		if errors.Is(err, bcode.ErrNoDexConnector) {
			var cc corev1.Secret
			Expect(yaml.Unmarshal([]byte(connectorConfig), &cc)).Should(BeNil())
			cc.Namespace = velatypes.DefaultKubeVelaNS
			Expect(k8sClient.Create(context.TODO(), &cc)).Should(BeNil())
			s, err = systemService.UpdateSystemInfo(context.TODO(), v1.SystemInfoRequest{LoginType: "dex"})
			Expect(err).Should(BeNil())
		}
		Expect(s.LoginType).Should(Equal("dex"))
		var secret corev1.Secret
		Expect(k8sClient.Get(context.TODO(), types.NamespacedName{Name: DexConfigSecret, Namespace: velatypes.DefaultKubeVelaNS}, &secret)).Should(BeNil())
		var dc model.DexConfig
		Expect(yaml.Unmarshal(secret.Data[secretDexConfigKey], &dc)).Should(BeNil())
		Expect(len(dc.StaticPasswords)).Should(Equal(1))
	})
})

var connectorConfig = `apiVersion: v1
data:
  github: eyJjbGllbnRJRCI6ImdpdGh1YiIsImNsaWVudFNlY3JldCI6ImdpdGh1YiIsInJlZGlyZWN0VVJJIjoiaHR0cDovLzEyNy4wLjAuMS9kZXgvY2FsbGJhY2sifQ==
kind: Secret
metadata:
  annotations:
    config.oam.dev/alias: ""
    config.oam.dev/description: ""
    config.oam.dev/sensitive: "false"
    config.oam.dev/template-namespace: vela-system
  labels:
    config.oam.dev/catalog: velacore-config
    config.oam.dev/scope: system
    config.oam.dev/sub-type: github
    config.oam.dev/type: dex-connector
  name: github
  namespace: vela-system
type: Opaque
`

var _ = Describe("Token signing key", func() {
	var systemService *systemInfoServiceImpl
	var ds datastore.DataStore
	database := "signing-key-test"

	BeforeEach(func() {
		var err error
		ds, err = NewDatastore(datastore.Config{Type: "kubeapi", Database: database})
		Expect(err).Should(BeNil())
		systemService = &systemInfoServiceImpl{Store: ds, KubeClient: k8sClient}
		info, err := systemService.Get(context.TODO())
		Expect(err).Should(BeNil())
		name := tokenSigningKeyName("", info.InstallID)
		_ = k8sClient.Delete(context.TODO(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name.Name, Namespace: name.Namespace}})
	})

	storedKeyAppearsIn := func(key string) bool {
		cms := &corev1.ConfigMapList{}
		Expect(k8sClient.List(context.TODO(), cms, client.InNamespace(database))).Should(Succeed())
		for _, cm := range cms.Items {
			for _, v := range cm.Data {
				if strings.Contains(v, key) {
					return true
				}
			}
		}
		return false
	}

	It("keeps the key in a Secret, out of the datastore, and reuses it", func() {
		Expect(systemService.Init(context.TODO())).Should(Succeed())
		secret := &corev1.Secret{}
		info, err := systemService.Get(context.TODO())
		Expect(err).Should(BeNil())
		Expect(k8sClient.Get(context.TODO(), tokenSigningKeyName("", info.InstallID), secret)).Should(Succeed())
		key := string(secret.Data[tokenSigningKeyField])
		Expect(len(key)).Should(BeNumerically(">=", 32))
		Expect(signedKey).Should(Equal(key))
		Expect(storedKeyAppearsIn(key)).Should(BeFalse(), "the datastore's ConfigMaps are readable by the view role")

		Expect(systemService.Init(context.TODO())).Should(Succeed())
		Expect(signedKey).Should(Equal(key), "a restart keeps the key, and the sessions signed with it")
	})

	It("drops a key the datastore still holds, and does not reuse it", func() {
		info, err := systemService.Get(context.TODO())
		Expect(err).Should(BeNil())
		info.SignedKey = "a-key-from-before-it-moved-to-a-secret"
		Expect(ds.Put(context.TODO(), info)).Should(Succeed())

		Expect(systemService.Init(context.TODO())).Should(Succeed())
		Expect(signedKey).ShouldNot(Equal("a-key-from-before-it-moved-to-a-secret"))
		Expect(storedKeyAppearsIn("a-key-from-before-it-moved-to-a-secret")).Should(BeFalse())
	})
})
