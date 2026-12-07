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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	workflowv1alpha1 "github.com/kubevela/workflow/api/v1alpha1"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1alpha1"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/config"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// A distribution's copy runs as a ref-objects component, which a cluster may allow
// only in the system namespace, so VelaUX writes a project's distributions there, as
// itself. It checks what the user could not be trusted to: the Configs are the
// project's or shared with it, and the targets are the project's. Project names have no dots, so
// <project>.<name> is one project's own.
var distributionNamespace = types.DefaultKubeVelaNS

// annotationDistributionName records the name the project gave a distribution, which
// its Application's name shortens past a label value's length.
const annotationDistributionName = "config.oam.dev/distribution-name"

// distributionAppName names a project's distribution in the system namespace. The name
// is the app.oam.dev/name label on every copy, so past 63 characters it is cut and
// ends in a hash of the whole.
func distributionAppName(project, name string) string {
	full := project + "." + name
	if len(full) <= validation.LabelValueMaxLength {
		return full
	}
	sum := sha256.Sum256([]byte(full))
	suffix := hex.EncodeToString(sum[:])[:8]
	head := strings.TrimRight(full[:validation.LabelValueMaxLength-len(suffix)-1], "-.")
	return head + "-" + suffix
}

// CreateConfigDistribution distributes the project's configs to its targets.
func (u *configServiceImpl) CreateConfigDistribution(ctx context.Context, project string, req apis.CreateConfigDistributionRequest) error {
	pro, err := u.ProjectService.GetProject(ctx, project)
	if err != nil {
		return err
	}
	spec, err := u.distributionSpec(ctx, pro, req)
	if err != nil {
		return err
	}
	// One written before in the project's namespace is saved there: moving it would
	// delete its copies and make them again.
	earlier := &v1beta1.Application{}
	err = u.KubeClient.Get(ctx, client.ObjectKey{Namespace: pro.GetNamespace(), Name: req.Name}, earlier)
	if err == nil && earlier.Labels[types.LabelConfigCatalog] == types.CatalogConfigDistribution {
		return u.Factory.CreateOrUpdateDistribution(ctx, pro.GetNamespace(), req.Name, spec)
	}
	if err != nil && !apierrors.IsNotFound(err) && !apierrors.IsForbidden(err) {
		return err
	}
	velaux := utils.AsVelaUXAdmin(ctx)
	appName := distributionAppName(pro.Name, req.Name)
	if err := u.Factory.CreateOrUpdateDistribution(velaux, distributionNamespace, appName, spec); err != nil {
		return err
	}
	return u.markDistribution(velaux, appName, pro.Name, req.Name)
}

// distributionSpec is the request with each Config named in the project's namespace,
// refused where it names another namespace or a target that is not the project's.
func (u *configServiceImpl) distributionSpec(ctx context.Context, pro *model.Project, req apis.CreateConfigDistributionRequest) (*config.CreateDistributionSpec, error) {
	owned, err := u.TargetService.ListTargets(ctx, 0, 0, pro.Name)
	if err != nil {
		return nil, err
	}
	allowed := map[config.ClusterTarget]bool{}
	for _, t := range owned.Targets {
		if t.Cluster != nil {
			allowed[config.ClusterTarget{ClusterName: t.Cluster.ClusterName, Namespace: t.Cluster.Namespace}] = true
		}
	}
	spec := &config.CreateDistributionSpec{}
	for _, t := range req.Targets {
		if t == nil || t.Namespace == "" || t.ClusterName == "" {
			continue
		}
		target := config.ClusterTarget{ClusterName: t.ClusterName, Namespace: t.Namespace}
		if !allowed[target] {
			return nil, bcode.ErrDistributionTarget
		}
		spec.Targets = append(spec.Targets, &target)
	}
	for _, c := range req.Configs {
		if c == nil || c.Name == "" {
			continue
		}
		ns := pro.GetNamespace()
		if c.Namespace != "" && c.Namespace != ns {
			if c.Namespace != GlobalConfigNamespace || !u.sharedWith(ctx, c.Name, pro.Name) {
				return nil, bcode.ErrDistributionConfig
			}
			ns = GlobalConfigNamespace
		}
		spec.Configs = append(spec.Configs, &config.NamespacedName{Name: c.Name, Namespace: ns})
	}
	if len(spec.Configs) == 0 || len(spec.Targets) == 0 {
		return nil, bcode.ErrNoConfigOrTarget
	}
	return spec, nil
}

// sharedWith is whether a config in the system namespace is the project's to send:
// one shared with every project, or kept for this one.
func (u *configServiceImpl) sharedWith(ctx context.Context, name, project string) bool {
	secret := &corev1.Secret{}
	if err := u.KubeClient.Get(utils.AsVelaUXAdmin(ctx), client.ObjectKey{Namespace: GlobalConfigNamespace, Name: name}, secret); err != nil {
		return false
	}
	if secret.Labels[types.LabelConfigCatalog] != types.VelaCoreConfig {
		return false
	}
	owner := secret.Labels[types.LabelConfigProject]
	return owner == "" || owner == project
}

// markDistribution marks a distribution as the project's, under the name it gave,
// which is how its list and deletion find it among every project's in the system
// namespace.
func (u *configServiceImpl) markDistribution(ctx context.Context, appName, project, name string) error {
	app := &v1beta1.Application{}
	if err := u.KubeClient.Get(ctx, client.ObjectKey{Namespace: distributionNamespace, Name: appName}, app); err != nil {
		return err
	}
	if app.Labels[types.LabelConfigProject] == project && app.Annotations[annotationDistributionName] == name {
		return nil
	}
	patch := client.MergeFrom(app.DeepCopy())
	if app.Labels == nil {
		app.Labels = map[string]string{}
	}
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	app.Labels[types.LabelConfigProject] = project
	app.Annotations[annotationDistributionName] = name
	return u.KubeClient.Patch(ctx, app, patch)
}

// ListConfigDistributions lists the project's distributions under the names it gave
// them: those in the system namespace, and any written before in its own.
func (u *configServiceImpl) ListConfigDistributions(ctx context.Context, project string) ([]*config.Distribution, error) {
	pro, err := u.ProjectService.GetProject(ctx, project)
	if err != nil {
		return nil, err
	}
	all, err := u.Factory.ListDistributions(utils.AsVelaUXAdmin(ctx), distributionNamespace)
	if err != nil {
		return nil, err
	}
	var list []*config.Distribution
	seen := map[string]bool{}
	for _, d := range all {
		name, ok := u.ownDistribution(ctx, pro.Name, d.Name)
		if !ok {
			continue
		}
		d.Name = name
		seen[name] = true
		list = append(list, d)
	}
	earlier, err := u.Factory.ListDistributions(ctx, pro.GetNamespace())
	if err != nil {
		return nil, err
	}
	for _, d := range earlier {
		app := &v1beta1.Application{}
		if err := u.KubeClient.Get(ctx, client.ObjectKey{Namespace: pro.GetNamespace(), Name: d.Name}, app); err != nil || app.DeletionTimestamp != nil {
			continue
		}
		if !seen[d.Name] {
			list = append(list, d)
		}
	}
	return list, nil
}

// ownDistribution is the name a project gave a distribution in the system namespace,
// if the distribution is the project's.
func (u *configServiceImpl) ownDistribution(ctx context.Context, project, appName string) (string, bool) {
	app := &v1beta1.Application{}
	if err := u.KubeClient.Get(utils.AsVelaUXAdmin(ctx), client.ObjectKey{Namespace: distributionNamespace, Name: appName}, app); err != nil {
		return "", false
	}
	name := app.Annotations[annotationDistributionName]
	if app.DeletionTimestamp != nil || app.Labels[types.LabelConfigProject] != project || name == "" || distributionAppName(project, name) != appName {
		return "", false
	}
	return name, true
}

// DeleteConfigDistribution deletes one of the project's distributions, and with it the
// copies in its targets, unless keepCopies.
func (u *configServiceImpl) DeleteConfigDistribution(ctx context.Context, project, name string, keepCopies bool) error {
	pro, err := u.ProjectService.GetProject(ctx, project)
	if err != nil {
		return err
	}
	deleted := false
	if _, ok := u.ownDistribution(ctx, pro.Name, distributionAppName(pro.Name, name)); ok {
		if err := u.deleteDistribution(utils.AsVelaUXAdmin(ctx), distributionNamespace, distributionAppName(pro.Name, name), keepCopies); err != nil && !errors.Is(err, config.ErrNotFoundDistribution) {
			return err
		}
		deleted = true
	}
	if err := u.deleteDistribution(ctx, pro.GetNamespace(), name, keepCopies); err != nil {
		if !errors.Is(err, config.ErrNotFoundDistribution) {
			return err
		}
		if !deleted {
			return bcode.ErrNotFoundDistribution
		}
	}
	return nil
}

// addDistributionStatus adds where the project sent c, for the Configs list. A config
// with no distribution has nothing to add; any other failure is only logged.
func (u *configServiceImpl) addDistributionStatus(ctx context.Context, c *config.Config, pro *model.Project) {
	if err := u.mergeDistributionStatus(ctx, c, pro); err != nil && !errors.Is(err, config.ErrNotFoundDistribution) {
		klog.Warningf("fail to merge the distribution status of %s/%s: %s", c.Namespace, c.Name, err.Error())
	}
}

// mergeDistributionStatus adds where the project sent the config to its targets: by
// the distribution in the system namespace, else by one written before in the project's.
func (u *configServiceImpl) mergeDistributionStatus(ctx context.Context, c *config.Config, pro *model.Project) error {
	appName := distributionAppName(pro.Name, config.DefaultDistributionName(c.Name))
	if _, ok := u.ownDistribution(ctx, pro.Name, appName); !ok {
		return u.Factory.MergeDistributionStatus(ctx, c, pro.GetNamespace())
	}
	app := &v1beta1.Application{}
	if err := u.KubeClient.Get(utils.AsVelaUXAdmin(ctx), client.ObjectKey{Namespace: distributionNamespace, Name: appName}, app); err != nil {
		return err
	}
	for _, policy := range app.Spec.Policies {
		if policy.Type != v1alpha1.TopologyPolicyType || policy.Properties == nil {
			continue
		}
		var spec v1alpha1.TopologyPolicySpec
		if err := json.Unmarshal(policy.Properties.Raw, &spec); err != nil {
			continue
		}
		status, message := string(workflowv1alpha1.WorkflowStepPhasePending), ""
		if app.Status.Workflow != nil {
			for _, step := range app.Status.Workflow.Steps {
				if step.Name == "deploy-"+policy.Name {
					status, message = string(step.Phase), step.Message
				}
			}
		}
		for _, cluster := range spec.Clusters {
			c.Targets = append(c.Targets, &config.ClusterTargetStatus{
				ClusterTarget: config.ClusterTarget{ClusterName: cluster, Namespace: spec.Namespace},
				Application:   config.NamespacedName{Name: app.Name, Namespace: app.Namespace},
				Status:        status,
				Message:       message,
			})
		}
	}
	return nil
}

// deleteProjectDistributions removes a project's distributions from the system
// namespace, as the project goes.
func deleteProjectDistributions(ctx context.Context, cli client.Client, project string) error {
	var apps v1beta1.ApplicationList
	if err := cli.List(utils.AsVelaUXAdmin(ctx), &apps, client.InNamespace(distributionNamespace), client.MatchingLabels{
		types.LabelConfigCatalog: types.CatalogConfigDistribution,
		types.LabelConfigProject: project,
	}); err != nil {
		return err
	}
	for i := range apps.Items {
		if err := config.DeleteDistributionKeepingCopies(utils.AsVelaUXAdmin(ctx), cli, apps.Items[i].Namespace, apps.Items[i].Name); err != nil && !errors.Is(err, config.ErrNotFoundDistribution) {
			return err
		}
	}
	return nil
}

// deleteDistribution deletes a distribution. KubeVela's garbage collection removes its
// copies from the targets, or with keepCopies releases them in place.
func (u *configServiceImpl) deleteDistribution(ctx context.Context, namespace, name string, keepCopies bool) error {
	app := &v1beta1.Application{}
	if err := u.KubeClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, app); err != nil {
		if apierrors.IsNotFound(err) {
			return config.ErrNotFoundDistribution
		}
		return err
	}
	if app.Labels[types.LabelConfigCatalog] != types.CatalogConfigDistribution {
		return config.ErrNotFoundDistribution
	}
	if keepCopies {
		return config.DeleteDistributionKeepingCopies(ctx, u.KubeClient, namespace, name)
	}
	return u.Factory.DeleteDistribution(ctx, namespace, name)
}
