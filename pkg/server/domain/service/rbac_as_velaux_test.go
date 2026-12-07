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
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apiserver/pkg/endpoints/request"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/pkg/auth"
	pkgconfig "github.com/oam-dev/kubevela/pkg/config"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/features"
	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/repository"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// recordWho records who each write to the cluster is made as.
func recordWho(who *[]string) client.Client {
	note := func(ctx context.Context) {
		name := "the ServiceAccount"
		if u, ok := request.UserFrom(ctx); ok && u != nil {
			name = u.GetName()
		}
		*who = append(*who, name)
	}
	return fake.NewClientBuilder().WithScheme(common2.Scheme).
		WithObjects(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "shop"}}).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				note(ctx)
				return c.Create(ctx, obj, opts...)
			},
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				note(ctx)
				return c.Update(ctx, obj, opts...)
			},
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				note(ctx)
				return c.Patch(ctx, obj, patch, opts...)
			},
			Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				note(ctx)
				return c.Delete(ctx, obj, opts...)
			},
		}).Build()
}

func TestVelaUXsGrantsAndNamespacesAreWrittenAsItsAdminWhoeverAsked(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	alice := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"project-creator"})
	target := &model.Target{Name: "eu", Project: "shop", Cluster: &model.ClusterTarget{ClusterName: "local", Namespace: "shop"}}

	writes := map[string]func(context.Context, client.Client) error{
		"project grant": func(ctx context.Context, cli client.Client) error {
			return managePrivilegesForProject(ctx, cli, &model.Project{Name: "shop", Namespace: "shop"}, false)
		},
		"environment grant": func(ctx context.Context, cli client.Client) error {
			return managePrivilegesForEnvironment(ctx, cli, &model.Env{Name: "prod", Project: "shop", Namespace: "shop"}, false)
		},
		"target grant": func(ctx context.Context, cli client.Client) error {
			return managePrivilegesForTarget(ctx, cli, target, false)
		},
		"admin role grant": func(ctx context.Context, cli client.Client) error {
			return managePrivilegesForAdminUser(ctx, cli, "admin", false)
		},
		"target namespace": func(ctx context.Context, cli client.Client) error {
			return repository.CreateTargetNamespace(ctx, cli, "local", "eu-ns", "eu")
		},
		"target namespace released": func(ctx context.Context, cli client.Client) error {
			return repository.DeleteTargetNamespace(ctx, cli, "local", "shop")
		},
	}
	for name, write := range writes {
		for _, ctx := range []context.Context{context.Background(), alice} {
			var who []string
			require.NoError(t, write(ctx, utils.NewAuthClient(recordWho(&who))), name)
			require.NotEmpty(t, who, name)
			for _, w := range who {
				assert.Equal(t, utils.UXServerUser, w, name)
			}
		}
	}
}

func TestVelaUXsOwnSecretsAreReadAndWrittenAsItsAdmin(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	alice := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"project-creator"})
	uses := map[string]func(context.Context, client.Client) error{
		"token signing key": func(ctx context.Context, cli client.Client) error {
			_, err := loadTokenSigningKey(ctx, cli, "", "install-1")
			return err
		},
		"dex-config made": func(ctx context.Context, cli client.Client) error {
			_, err := initDexConfig(ctx, cli, "http://velaux.example.com")
			return err
		},
		"dex-config read": func(ctx context.Context, cli client.Client) error {
			if _, err := initDexConfig(context.Background(), cli, "http://velaux.example.com"); err != nil {
				return err
			}
			_, err := getDexConfig(ctx, cli)
			return err
		},
		"dex restarted": func(ctx context.Context, cli client.Client) error {
			return restartDex(ctx, cli)
		},
		"dex connectors": func(ctx context.Context, cli client.Client) error {
			_, err := utils.GetDexConnectors(ctx, cli)
			return err
		},
	}
	for name, use := range uses {
		for _, ctx := range []context.Context{context.Background(), alice} {
			var who []string
			require.NoError(t, use(ctx, utils.NewAuthClient(recordAll(&who))), name)
			require.NotEmpty(t, who, name)
			for _, w := range who {
				assert.Equal(t, utils.UXServerUser, w, name)
			}
		}
	}
}

// recordAll records who each call to the cluster, reads included, is made as.
func recordAll(who *[]string) client.Client {
	note := func(ctx context.Context) {
		name := "the ServiceAccount"
		if u, ok := request.UserFrom(ctx); ok && u != nil {
			name = u.GetName()
		}
		*who = append(*who, name)
	}
	writes := recordWho(who)
	return interceptor.NewClient(writes.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			note(ctx)
			return c.Get(ctx, key, obj, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			note(ctx)
			return c.List(ctx, list, opts...)
		},
	})
}

func TestAProjectsNamespaceIsMadeAsVelaUXsAdminWhoeverAsked(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	alice := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"project-creator"})
	for i, ctx := range []context.Context{context.Background(), alice} {
		store, err := kubeapi.New(context.Background(), datastore.Config{Database: "kubevela"}, fake.NewClientBuilder().WithScheme(common2.Scheme).Build())
		require.NoError(t, err)
		var who []string
		svc := &projectServiceImpl{Store: store, K8sClient: utils.NewAuthClient(recordWho(&who)), RbacService: &rbacServiceImpl{Store: store}}
		_, err = svc.CreateProject(ctx, apisv1.CreateProjectRequest{Name: fmt.Sprintf("shop-%d", i)})
		require.NoError(t, err)
		require.NotEmpty(t, who)
		for _, w := range who {
			assert.Equal(t, utils.UXServerUser, w)
		}
	}
}

func TestAProjectsMissingNamespaceIsRemadeAsVelaUXsAdmin(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	alice := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"project-viewer"})
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "kubevela"}, fake.NewClientBuilder().WithScheme(common2.Scheme).Build())
	require.NoError(t, err)
	require.NoError(t, store.Add(context.Background(), &model.Project{Name: "gone", Namespace: "gone"}))
	var who []string
	svc := &projectServiceImpl{Store: store, K8sClient: utils.NewAuthClient(recordAll(&who))}
	_, err = svc.GetProject(alice, "gone")
	require.NoError(t, err)
	require.NotEmpty(t, who)
	for _, w := range who {
		assert.Equal(t, utils.UXServerUser, w)
	}
}

func TestAWebhookTriggerDeploysAsItsProject(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	ctx := asTrigger(context.Background(), &model.ApplicationTrigger{Name: "on-push"}, &model.Application{Name: "web", Project: "shop"})
	u, ok := request.UserFrom(utils.ContextWithUserInfo(ctx))
	require.True(t, ok)
	assert.Equal(t, utils.UXTriggerUserPrefix+"on-push", u.GetName())
	assert.Equal(t, []string{utils.KubeVelaProjectGroupPrefix + "shop", auth.KubeVelaClientGroup}, u.GetGroups())
}

func TestGlobalConfigsAreReadAsVelaUXsAdmin(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	reader := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"config-viewer"})
	var who []string
	cli := utils.NewAuthClient(recordAll(&who))
	svc := &configServiceImpl{KubeClient: cli, Factory: pkgconfig.NewConfigFactory(cli)}
	_, err := svc.ListConfigs(reader, "", "", false)
	require.NoError(t, err)
	require.NotEmpty(t, who)
	for _, w := range who {
		assert.Equal(t, utils.UXServerUser, w, "VelaUX reads the configs and withholds what is sensitive itself")
	}
}

func TestAnUpgradeKeepsWhatEachWritingRoleCouldDo(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	ctx := context.Background()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, fake.NewClientBuilder().WithScheme(common2.Scheme).Build())
	require.NoError(t, err)
	for _, e := range []datastore.Entity{
		&model.Permission{Name: "addon-management", Resources: []string{"addon:*"}, Actions: []string{"*"}, Effect: "Allow"},
		&model.Permission{Name: "addon-view", Resources: []string{"addon:*"}, Actions: []string{"detail", "list"}, Effect: "Allow"},
		&model.Permission{Name: "user-management", Resources: []string{"user:*"}, Actions: []string{"*"}, Effect: "Allow"},
		&model.Role{Name: "admin", Permissions: []string{"admin"}},
		&model.Role{Name: "deployer", Permissions: []string{"addon-management"}},
		&model.Role{Name: "watcher", Permissions: []string{"addon-view"}},
		&model.Role{Name: "people", Permissions: []string{"user-management"}},
	} {
		require.NoError(t, store.Add(ctx, e))
	}
	cluster := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	p := &rbacServiceImpl{Store: store, KubeClient: cluster}

	missing, err := p.writingRolesWithoutTheirGroup(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"deployer"}, missing, "a role writing to the cluster needs its group bound; reads and VelaUX's own records do not")

	require.NoError(t, migrateWritingRoleGroups(ctx, p))
	bound := &rbacv1.ClusterRoleBinding{}
	require.NoError(t, cluster.Get(ctx, client.ObjectKey{Name: utils.UXRoleGroupPrefix + "deployer"}, bound))
	assert.Equal(t, "cluster-admin", bound.RoleRef.Name, "it keeps what it could do through kubevela:ux")
	for _, r := range []string{"watcher", "people", "admin"} {
		assert.True(t, kerrors.IsNotFound(cluster.Get(ctx, client.ObjectKey{Name: utils.UXRoleGroupPrefix + r}, &rbacv1.ClusterRoleBinding{})), r)
	}
	missing, err = p.writingRolesWithoutTheirGroup(ctx)
	require.NoError(t, err)
	assert.Empty(t, missing)
}

func TestDefKitsRecordsAreReadAsVelaUXsAdmin(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	viewer := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"defkit-viewer"})
	var who []string
	svc := &defkitServiceImpl{KubeClient: utils.NewAuthClient(recordAll(&who))}
	_, err := svc.renderFor(viewer, &v1beta1.Application{ObjectMeta: metav1.ObjectMeta{Name: "defs"}})
	require.NoError(t, err)
	_, err = svc.ListRepositories(viewer)
	require.NoError(t, err)
	require.NotEmpty(t, who)
	for _, w := range who {
		assert.Equal(t, utils.UXServerUser, w, "the render Job's records are read by VelaUX after its own check")
	}
}

func TestAConfigWriteTheClusterRefusesSaysSo(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	alice := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"fresh"})
	refuseAlice := func(ctx context.Context) error {
		if u, ok := request.UserFrom(ctx); ok && u != nil && u.GetName() == "alice" {
			return kerrors.NewForbidden(corev1.Resource("secrets"), "", fmt.Errorf("alice may not"))
		}
		return nil
	}
	cli := interceptor.NewClient(fake.NewClientBuilder().WithScheme(common2.Scheme).Build(), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := refuseAlice(ctx); err != nil {
				return err
			}
			return c.Get(ctx, key, obj, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if err := refuseAlice(ctx); err != nil {
				return err
			}
			return c.List(ctx, list, opts...)
		},
	})
	auth := utils.NewAuthClient(cli)
	svc := &configServiceImpl{KubeClient: auth, Factory: pkgconfig.NewConfigFactory(auth)}
	_, err := svc.CreateConfig(alice, "", apisv1.CreateConfigRequest{Name: "reg", Properties: "{}", Template: apisv1.NamespacedName{Name: "nope", Namespace: "vela-system"}})
	require.Error(t, err)
	assert.NotErrorIs(t, err, bcode.ErrConfigExist, "a name nobody holds is not reported as taken")
}

func TestAWorkflowsContextIsReadAsVelaUXsAdmin(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	ctx := context.Background()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, fake.NewClientBuilder().WithScheme(common2.Scheme).Build())
	require.NoError(t, err)
	var who []string
	w := &workflowServiceImpl{Store: store, KubeClient: utils.NewAuthClient(recordAll(&who))}
	app := &v1beta1.Application{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "shop", Annotations: map[string]string{}}}
	app.Status.Workflow = &common.WorkflowStatus{ContextBackend: &corev1.ObjectReference{Namespace: "shop", Name: "workflow-web-context"}}
	_ = w.syncRecordFromApplicationStatus(ctx, app, &model.WorkflowRecord{Name: "r1"}, &model.ApplicationRevision{Version: "v1"}, nil)
	require.NotEmpty(t, who)
	assert.Equal(t, utils.UXServerUser, who[0], "the sync has no caller: VelaUX reads an Application's workflow context itself")
}

func TestAccessLeftByDeletedProjectsIsListedAsVelaUXsAdmin(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	ctx := context.Background()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, fake.NewClientBuilder().WithScheme(common2.Scheme).Build())
	require.NoError(t, err)
	var who []string
	svc := &projectServiceImpl{Store: store, K8sClient: utils.NewAuthClient(recordAll(&who))}
	_, err = svc.ListStaleProjectAccess(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, who)
	for _, w := range who {
		assert.Equal(t, utils.UXServerUser, w, "the grants VelaUX made are looked over by VelaUX's admin")
	}
}

func TestAPortalGrantsNothingOnItsCluster(t *testing.T) {
	ctx := context.Background()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, fake.NewClientBuilder().WithScheme(common2.Scheme).Build())
	require.NoError(t, err)
	var who []string
	p := &rbacServiceImpl{Store: store, KubeClient: recordWho(&who), Portal: true}
	require.NoError(t, p.Init(ctx))
	require.NoError(t, store.Add(ctx, &model.Role{Name: "deployer", Permissions: []string{"addon-management"}}))
	require.NoError(t, migrateWritingRoleGroups(ctx, p))
	assert.Empty(t, who, "a portal has no KubeVela to grant on")
}

func TestAPipelinesRunsAreReadAsTheCallerInItsProject(t *testing.T) {
	require.NoError(t, features.APIServerMutableFeatureGate.Set("EnableImpersonation=true"))
	alice := utils.WithUserRole(utils.WithUsername(context.Background(), "alice"), []string{"pipeline-viewer"})
	var groups [][]string
	cli := interceptor.NewClient(fake.NewClientBuilder().WithScheme(common2.Scheme).Build(), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if u, ok := request.UserFrom(ctx); ok && u != nil {
				groups = append(groups, u.GetGroups())
			} else {
				groups = append(groups, []string{"the ServiceAccount"})
			}
			return c.List(ctx, list, opts...)
		},
	})
	p := pipelineServiceImpl{KubeClient: utils.NewAuthClient(cli)}
	_, _ = p.getPipelineInfo(alice, &model.Pipeline{Name: "build", Project: "shop"}, "shop")
	require.NotEmpty(t, groups)
	assert.Equal(t, []string{utils.KubeVelaProjectGroupPrefix + "shop", auth.KubeVelaClientGroup}, groups[0])
}
