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

	rbacv1 "k8s.io/api/rbac/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/pkg/multicluster"
	velautils "github.com/oam-dev/kubevela/pkg/utils"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/utils"
)

// uxReaderRules is what a non-admin outside a project may read on any cluster: only through
// VelaUX, which alone may act in kubevela:ux:reader, and never Secrets.
var uxReaderRules = []rbacv1.PolicyRule{
	{APIGroups: []string{""}, Resources: []string{"configmaps"}, ResourceNames: []string{"vela-addon-registry"}, Verbs: []string{"get"}},
	{APIGroups: []string{"core.oam.dev"}, Resources: []string{"applications", "resourcetrackers", "componentdefinitions", "traitdefinitions", "policydefinitions",
		"workflowstepdefinitions", "sourcedefinitions", "definitionrevisions"}, Verbs: []string{"get", "list", "watch"}},
	{APIGroups: []string{"config.oam.dev"}, Resources: []string{"configs", "configtemplates"}, Verbs: []string{"get", "list", "watch"}},
	{APIGroups: []string{"cue.oam.dev"}, Resources: []string{"packages"}, Verbs: []string{"get", "list", "watch"}},
}

// grantUXOnCluster gives VelaUX's groups their rights on a cluster: kubevela:ux:admin is bound to
// cluster-admin, and kubevela:ux:reader to a ClusterRole of uxReaderRules. A kubevela:ux binding
// is left as it is. cli must act as VelaUX: the requesting user has no rights on the cluster until
// these exist.
func grantUXOnCluster(ctx context.Context, cli client.Client, cluster string) error {
	ctx = multicluster.ContextWithClusterName(ctx, cluster)
	reader := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: utils.UXReaderGroup}}
	existing := &rbacv1.ClusterRole{}
	switch err := cli.Get(ctx, client.ObjectKey{Name: reader.Name}, existing); {
	case kerrors.IsNotFound(err):
		reader.Rules = uxReaderRules
		if err := cli.Create(ctx, reader); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		existing.Rules = uxReaderRules
		if err := cli.Update(ctx, existing); err != nil {
			return err
		}
	}
	if err := bindGroup(ctx, cli, utils.UXAdminGroup, "cluster-admin"); err != nil {
		return err
	}
	return bindGroup(ctx, cli, utils.UXReaderGroup, utils.UXReaderGroup)
}

// bindGroup binds group to the ClusterRole role, in a ClusterRoleBinding named after the group.
func bindGroup(ctx context.Context, cli client.Client, group, role string) error {
	want := rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: group},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.GroupKind, APIGroup: rbacv1.GroupName, Name: group}},
	}
	existing := &rbacv1.ClusterRoleBinding{}
	err := cli.Get(ctx, client.ObjectKey{Name: group}, existing)
	if kerrors.IsNotFound(err) {
		return cli.Create(ctx, &want)
	}
	if err != nil {
		return err
	}
	if existing.RoleRef != want.RoleRef {
		// roleRef is immutable.
		if err := cli.Delete(ctx, existing); err != nil {
			return err
		}
		return cli.Create(ctx, &want)
	}
	existing.Subjects = want.Subjects
	return cli.Update(ctx, existing)
}

// grantUXOnEveryCluster gives VelaUX's groups their rights on the hub and on each joined cluster,
// so clusters joined before a group existed have it too. The hub is written as VelaUX's admin, or,
// on an install that has bound only kubevela:ux, in that group; a cluster that can't be reached is
// left for its next join or start.
func (c *clusterServiceImpl) grantUXOnEveryCluster(ctx context.Context) error {
	err := grantUXOnCluster(utils.AsVelaUXAdmin(ctx), c.K8sClient, multicluster.ClusterLocalName)
	if kerrors.IsForbidden(err) {
		err = grantUXOnCluster(utils.AsUXDefaultGroup(ctx), c.K8sClient, multicluster.ClusterLocalName)
	}
	if err != nil {
		return fmt.Errorf("VelaUX could not give its groups their rights on this cluster: bind the group %s to cluster-admin, "+
			"or start VelaUX with --feature-gates=EnableImpersonation=false: %w", utils.UXAdminGroup, err)
	}
	clusters, err := c.Store.List(ctx, &model.Cluster{}, nil)
	if err != nil {
		return err
	}
	for _, entity := range clusters {
		cluster, ok := entity.(*model.Cluster)
		if !ok || cluster.Name == multicluster.ClusterLocalName {
			continue
		}
		if err := grantUXOnCluster(ctx, c.ServerKubeClient, cluster.Name); err != nil {
			klog.Warningf("could not give VelaUX's groups their rights on cluster %s: %v", velautils.Sanitize(cluster.Name), err)
		}
	}
	return nil
}
