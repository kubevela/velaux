/*
Copyright 2021 The KubeVela Authors.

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
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	wfTypesv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
	"github.com/kubevela/pkg/controller/reconciler"
	"github.com/kubevela/pkg/util/slices"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/condition"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1alpha1"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	velatypes "github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/appfile"
	"github.com/oam-dev/kubevela/pkg/appfile/dryrun"
	"github.com/oam-dev/kubevela/pkg/multicluster"
	"github.com/oam-dev/kubevela/pkg/oam"
	pkgUtils "github.com/oam-dev/kubevela/pkg/utils"
	appUtil "github.com/oam-dev/kubevela/pkg/utils/app"
	"github.com/oam-dev/kubevela/pkg/utils/apply"
	commonutil "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/repository"
	"github.com/kubevela/velaux/pkg/server/event/sync/convert"
	"github.com/kubevela/velaux/pkg/server/infrastructure/clients"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	assembler "github.com/kubevela/velaux/pkg/server/interfaces/api/assembler/v1"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// PolicyType build-in policy type
type PolicyType string

const (
	defaultTokenLen int = 16
)

// ApplicationService application service
type ApplicationService interface {
	// GetApplicationResourceTree is the resource tree an env deploys, with kstatus
	// health for the kinds KubeVela does not check itself.
	GetApplicationResourceTree(ctx context.Context, app *model.Application, envName string, opts ResourceTreeOptions) (*apisv1.VelaQLViewResponse, error)
	// GetApplicationDataFlows is what moves between the sources and components an env deploys.
	GetApplicationDataFlows(ctx context.Context, app *model.Application, envName string) (*apisv1.ApplicationDataFlowsResponse, error)
	ListApplications(ctx context.Context, listOptions apisv1.ListApplicationOptions) ([]*apisv1.ApplicationBase, error)
	GetApplication(ctx context.Context, appName string) (*model.Application, error)
	GetApplicationStatus(ctx context.Context, app *model.Application, envName string) (*apisv1.ApplicationStatus, error)
	SetApplicationPaused(ctx context.Context, app *model.Application, envName string, paused bool) error
	SetReconcileInterval(ctx context.Context, app *model.Application, envName string, interval string) error
	RestartWorkflow(ctx context.Context, app *model.Application, envName string, schedule string) error
	CancelWorkflowRestart(ctx context.Context, app *model.Application, envName string) error
	GetApplicationStatusFromAllEnvs(ctx context.Context, app *model.Application) ([]*apisv1.ApplicationStatusResponse, error)
	DetailApplication(ctx context.Context, app *model.Application) (*apisv1.DetailApplicationResponse, error)
	PublishApplicationTemplate(ctx context.Context, app *model.Application) (*apisv1.ApplicationTemplateBase, error)
	CreateApplication(context.Context, apisv1.CreateApplicationRequest) (*apisv1.ApplicationBase, error)
	UpdateApplication(context.Context, *model.Application, apisv1.UpdateApplicationRequest) (*apisv1.ApplicationBase, error)
	DeleteApplication(ctx context.Context, app *model.Application) error
	Deploy(ctx context.Context, app *model.Application, req apisv1.ApplicationDeployRequest) (*apisv1.ApplicationDeployResponse, error)
	GetApplicationComponent(ctx context.Context, app *model.Application, componentName string) (*model.ApplicationComponent, error)
	ListComponents(ctx context.Context, app *model.Application, op apisv1.ListApplicationComponentOptions) ([]*apisv1.ComponentBase, error)
	CreateComponent(ctx context.Context, app *model.Application, com apisv1.CreateComponentRequest) (*apisv1.ComponentBase, error)
	DetailComponent(ctx context.Context, app *model.Application, componentName string) (*apisv1.DetailComponentResponse, error)
	DeleteComponent(ctx context.Context, app *model.Application, component *model.ApplicationComponent) error
	UpdateComponent(ctx context.Context, app *model.Application, component *model.ApplicationComponent, req apisv1.UpdateApplicationComponentRequest) (*apisv1.ComponentBase, error)
	ListPolicies(ctx context.Context, app *model.Application) ([]*apisv1.PolicyBase, error)
	CreatePolicy(ctx context.Context, app *model.Application, policy apisv1.CreatePolicyRequest) (*apisv1.PolicyBase, error)
	ListSources(ctx context.Context, app *model.Application) []*apisv1.SourceBase
	DetailSource(ctx context.Context, app *model.Application, name string) (*apisv1.SourceBase, error)
	ListApplicationTraits(ctx context.Context, app *model.Application, compName string) ([]*apisv1.ApplicationTrait, error)
	DetailApplicationTrait(ctx context.Context, app *model.Application, compName, traitType string) (*apisv1.ApplicationTrait, error)
	GetAppliedResources(ctx context.Context, app *model.Application, envName string) ([]apisv1.AppliedResource, error)
	CreateSource(ctx context.Context, app *model.Application, req apisv1.CreateSourceRequest) (*apisv1.SourceBase, error)
	UpdateSource(ctx context.Context, app *model.Application, name string, req apisv1.UpdateSourceRequest) (*apisv1.SourceBase, error)
	DeleteSource(ctx context.Context, app *model.Application, name string) error
	DetailPolicy(ctx context.Context, app *model.Application, policyName string) (*apisv1.DetailPolicyResponse, error)
	DeletePolicy(ctx context.Context, app *model.Application, policyName string, force bool) error
	UpdatePolicy(ctx context.Context, app *model.Application, policyName string, policy apisv1.UpdatePolicyRequest) (*apisv1.DetailPolicyResponse, error)
	CreateApplicationTrait(ctx context.Context, app *model.Application, component *model.ApplicationComponent, req apisv1.CreateApplicationTraitRequest) (*apisv1.ApplicationTrait, error)
	DeleteApplicationTrait(ctx context.Context, app *model.Application, component *model.ApplicationComponent, traitType string) error
	UpdateApplicationTrait(ctx context.Context, app *model.Application, component *model.ApplicationComponent, traitType string, req apisv1.UpdateApplicationTraitRequest) (*apisv1.ApplicationTrait, error)
	ListRevisions(ctx context.Context, appName, envName, status string, page, pageSize int) (*apisv1.ListRevisionsResponse, error)
	DetailRevision(ctx context.Context, appName, revisionName string) (*apisv1.DetailRevisionResponse, error)
	RollbackWithRevision(ctx context.Context, app *model.Application, revisionName string) (*apisv1.ApplicationRollbackResponse, error)
	Statistics(ctx context.Context, app *model.Application) (*apisv1.ApplicationStatisticsResponse, error)
	ListRecords(ctx context.Context, appName string) (*apisv1.ListWorkflowRecordsResponse, error)
	CompareApp(ctx context.Context, app *model.Application, compareReq apisv1.AppCompareReq) (*apisv1.AppCompareResponse, error)
	ResetAppToLatestRevision(ctx context.Context, appName string) (*apisv1.AppResetResponse, error)
	DryRunAppOrRevision(ctx context.Context, app *model.Application, dryRunReq apisv1.AppDryRunReq) (*apisv1.AppDryRunResponse, error)
	CreateApplicationTrigger(ctx context.Context, app *model.Application, req apisv1.CreateApplicationTriggerRequest) (*apisv1.ApplicationTriggerBase, error)
	ListApplicationTriggers(ctx context.Context, app *model.Application) ([]*apisv1.ApplicationTriggerBase, error)
	DeleteApplicationTrigger(ctx context.Context, app *model.Application, triggerName string) error
	UpdateApplicationTrigger(ctx context.Context, app *model.Application, token string, req apisv1.UpdateApplicationTriggerRequest) (*apisv1.ApplicationTriggerBase, error)
}

type applicationServiceImpl struct {
	Store             datastore.DataStore `inject:"datastore"`
	KubeClient        client.Client       `inject:"kubeClient"`
	ServerKubeClient  client.Client       `inject:"serverKubeClient"`
	KubeConfig        *rest.Config        `inject:"kubeConfig"`
	Apply             apply.Applicator    `inject:"apply"`
	WorkflowService   WorkflowService     `inject:""`
	EnvService        EnvService          `inject:""`
	EnvBindingService EnvBindingService   `inject:""`
	TargetService     TargetService       `inject:""`
	DefinitionService DefinitionService   `inject:""`
	ProjectService    ProjectService      `inject:""`
	UserService       UserService         `inject:""`
	VelaQLService     VelaQLService       `inject:""`
}

// NewApplicationService new application service
func NewApplicationService() ApplicationService {
	return &applicationServiceImpl{}
}

// addonFilter reports whether an application is listed for an addons option:
// exclude leaves out the applications addons install, only keeps them alone.
func addonFilter(app *model.Application, addons string) bool {
	isAddon := app.Labels[model.LabelSyncAddon] != ""
	switch addons {
	case "exclude":
		return !isAddon
	case "only":
		return isAddon
	}
	return true
}

func listApp(ctx context.Context, ds datastore.DataStore, listOptions apisv1.ListApplicationOptions) ([]*model.Application, error) {
	var app = model.Application{}
	var err error
	var envBinding []*apisv1.EnvBindingBase
	if listOptions.Env != "" || listOptions.TargetName != "" {
		envBinding, err = repository.ListFullEnvBinding(ctx, ds, repository.EnvListOption{})
		if err != nil {
			klog.Errorf("list envbinding for list application in env %s err %v", pkgUtils.Sanitize(listOptions.Env), err)
			return nil, err
		}
	}
	var filterOptions datastore.FilterOptions
	if len(listOptions.Projects) > 0 {
		filterOptions.In = append(filterOptions.In, datastore.InQueryOption{
			Key:    keyProject,
			Values: listOptions.Projects,
		})
	}
	entities, err := ds.List(ctx, &app, &datastore.ListOptions{FilterOptions: filterOptions})
	if err != nil {
		return nil, err
	}
	var list []*model.Application
	for _, entity := range entities {
		appModel, ok := entity.(*model.Application)
		if !ok {
			continue
		}
		if !matchesQuery(appModel, listOptions.Query) {
			continue
		}
		if !addonFilter(appModel, listOptions.Addons) {
			continue
		}
		if listOptions.TargetName != "" {
			targetIsContain, _ := CheckAppEnvBindingsContainTarget(envBinding, listOptions.TargetName)
			if !targetIsContain {
				continue
			}
		}
		if len(envBinding) > 0 && listOptions.Env != "" {
			check := func() bool {
				for _, eb := range envBinding {
					if eb.Name == listOptions.Env && appModel.PrimaryKey() == eb.AppDeployName {
						return true
					}
				}
				return false
			}
			if !check() {
				continue
			}
		}
		if len(listOptions.Labels) > 0 {
			matchLabels := false
			for k, v := range listOptions.Labels {
				if appModel.Labels != nil && appModel.Labels[k] == v {
					matchLabels = true
				}
			}
			if !matchLabels {
				continue
			}
		}
		list = append(list, appModel)
	}
	return list, nil
}

// ListApplications list applications
func (c *applicationServiceImpl) ListApplications(ctx context.Context, listOptions apisv1.ListApplicationOptions) ([]*apisv1.ApplicationBase, error) {
	userName, ok := ctx.Value(&apisv1.CtxKeyUser).(string)
	if !ok {
		return nil, bcode.ErrUnauthorized
	}
	projects, err := c.ProjectService.ListUserProjects(ctx, userName)
	if err != nil {
		return nil, err
	}
	var availableProjectNames []string
	for _, project := range projects {
		availableProjectNames = append(availableProjectNames, project.Name)
	}
	if len(availableProjectNames) == 0 {
		return []*apisv1.ApplicationBase{}, nil
	}
	if len(listOptions.Projects) > 0 {
		if !utils.SliceIncludeSlice(availableProjectNames, listOptions.Projects) {
			return []*apisv1.ApplicationBase{}, nil
		}
	}
	if len(listOptions.Projects) == 0 {
		listOptions.Projects = availableProjectNames
	}
	apps, err := listApp(ctx, c.Store, listOptions)
	if err != nil {
		return nil, err
	}
	var statuses map[string][]*apisv1.ApplicationStatusResponse
	if listOptions.WithStatus {
		if statuses, err = c.statusesOfApps(ctx, apps); err != nil {
			klog.Warningf("summarising the status of the applications: %s", err.Error())
		}
	}
	var list []*apisv1.ApplicationBase
	for _, app := range apps {
		appBase := assembler.ConvertAppModelToBase(app, projects)
		if statuses != nil {
			appBase.Status = SummariseAppStatus(statuses[app.PrimaryKey()])
		}
		list = append(list, appBase)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].UpdateTime.Unix() > list[j].UpdateTime.Unix()
	})
	return list, nil
}

// GetApplication get application model
func (c *applicationServiceImpl) GetApplication(ctx context.Context, appName string) (*model.Application, error) {
	var app = model.Application{
		Name: appName,
	}
	if err := c.Store.Get(ctx, &app); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrApplicationNotExist
		}
		return nil, err
	}
	return &app, nil
}

// DetailApplication detail application  info
func (c *applicationServiceImpl) DetailApplication(ctx context.Context, app *model.Application) (*apisv1.DetailApplicationResponse, error) {
	var project *apisv1.ProjectBase
	if app.Project != "" {
		var err error
		project, err = c.ProjectService.DetailProject(ctx, app.Project)
		if err != nil {
			return nil, bcode.ErrProjectIsNotExist
		}
	}
	base := assembler.ConvertAppModelToBase(app, []*apisv1.ProjectBase{project})
	policies, err := repository.ListApplicationPolicies(ctx, c.Store, app)
	if err != nil {
		return nil, err
	}
	componentNum, err := c.Store.Count(ctx, &model.ApplicationComponent{AppPrimaryKey: app.PrimaryKey()}, &datastore.FilterOptions{})
	if err != nil {
		return nil, err
	}
	envBindings, err := c.EnvBindingService.GetEnvBindings(ctx, app)
	if err != nil {
		return nil, err
	}
	var policyNames []string
	var envBindingNames []string
	for _, p := range policies {
		policyNames = append(policyNames, p.Name)
	}
	for _, e := range envBindings {
		envBindingNames = append(envBindingNames, e.Name)
	}
	var detail = &apisv1.DetailApplicationResponse{
		ApplicationBase: *base,
		Policies:        policyNames,
		EnvBindings:     envBindingNames,
		ResourceInfo: apisv1.ApplicationResourceInfo{
			ComponentNum: componentNum,
		},
	}
	return detail, nil
}

// GetApplicationStatus get application status from controller cluster
func (c *applicationServiceImpl) GetApplicationStatus(ctx context.Context, appmodel *model.Application, envName string) (*apisv1.ApplicationStatus, error) {
	env, err := c.EnvService.GetEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	envBinding, err := c.EnvBindingService.GetEnvBinding(ctx, appmodel, envName)
	if err != nil {
		return nil, err
	}
	status, err := c.applicationStatus(ctx, env.Namespace, envBinding.AppDeployName)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	return status, err
}

// GetAppliedResources is what an env's Application applied; none where it is not deployed.
func (c *applicationServiceImpl) GetAppliedResources(ctx context.Context, app *model.Application, envName string) ([]apisv1.AppliedResource, error) {
	status, err := c.GetApplicationStatus(ctx, app, envName)
	if err != nil {
		return nil, err
	}
	return appliedResourcesFrom(status), nil
}

// appliedResourcesFrom is the objects a status says were applied. KubeVela
// leaves the cluster empty for the hub.
func appliedResourcesFrom(status *apisv1.ApplicationStatus) []apisv1.AppliedResource {
	out := []apisv1.AppliedResource{}
	if status == nil {
		return out
	}
	for _, r := range status.AppliedResources {
		cluster := r.Cluster
		if cluster == "" {
			cluster = multicluster.ClusterLocalName
		}
		out = append(out, apisv1.AppliedResource{Cluster: cluster, APIVersion: r.APIVersion, Kind: r.Kind, Namespace: r.Namespace, Name: r.Name})
	}
	return out
}

// recordDeployedGeneration annotates the Application with the generation VelaUX just deployed, so a later change made
// elsewhere can be told apart. Annotations don't move the generation.
func (c *applicationServiceImpl) recordDeployedGeneration(ctx context.Context, app *v1beta1.Application) error {
	var current v1beta1.Application
	if err := c.KubeClient.Get(ctx, client.ObjectKeyFromObject(app), &current); err != nil {
		return err
	}
	patch := client.MergeFrom(current.DeepCopy())
	metav1.SetMetaDataAnnotation(&current.ObjectMeta, model.AnnotationDeployedGeneration, strconv.FormatInt(current.Generation, 10))
	return c.KubeClient.Patch(ctx, &current, patch)
}

// applicationStatus reads an Application's status from the cluster.
func (c *applicationServiceImpl) applicationStatus(ctx context.Context, namespace, name string) (*apisv1.ApplicationStatus, error) {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(v1beta1.ApplicationKindVersionKind)
	if err := c.KubeClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, obj); err != nil {
		return nil, err
	}
	return applicationStatusFrom(obj)
}

// applicationStatusFrom decodes an Application's status: KubeVela's fields into
// its types, and its component dependencies, which those types predate, beside
// them. Only the status goes through the typed conversion.
func applicationStatusFrom(obj *unstructured.Unstructured) (*apisv1.ApplicationStatus, error) {
	status := &apisv1.ApplicationStatus{}
	raw, _ := obj.Object["status"].(map[string]interface{})
	if raw != nil {
		// dependencies is left to dependenciesOf, which skips a malformed value
		// instead of failing the status.
		fields := make(map[string]interface{}, len(raw))
		for k, v := range raw {
			if k != "dependencies" {
				fields[k] = v
			}
		}
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(fields, &status.AppStatus); err != nil {
			return nil, err
		}
	}
	status.Dependencies = dependenciesOf(obj, raw)
	status.Redirects = redirectsOf(status.Conditions)
	status.Paused = reconciler.IsPaused(obj)
	annotations := obj.GetAnnotations()
	status.ReconcileInterval = annotations[oam.AnnotationReconcileInterval]
	status.RestartWorkflow = annotations[oam.AnnotationWorkflowRestart]
	status.AutoUpdate = annotations[oam.AnnotationAutoUpdate] == True
	if deployed, ok := annotations[model.AnnotationDeployedGeneration]; ok {
		status.ChangedOutsideVelaUX = deployed != strconv.FormatInt(obj.GetGeneration(), 10)
	}
	if obj.GetGeneration() > status.ObservedGeneration {
		status.Phase = common.ApplicationStarting
	}
	if obj.GetDeletionTimestamp() != nil {
		status.Phase = common.ApplicationDeleting
	}
	return status, nil
}

// redirectedCondition is the condition KubeVela lists an Application's
// redirected types on; its controller keeps the type unexported.
const redirectedCondition = "Redirected"

// redirectsOf reads the redirected types off the Redirected condition. KubeVela
// before 1.12 sets none, so there are none.
func redirectsOf(conditions []condition.Condition) []apisv1.TypeRedirect {
	var out []apisv1.TypeRedirect
	for _, c := range conditions {
		if c.Type != redirectedCondition || c.Status != corev1.ConditionTrue {
			continue
		}
		for _, r := range appfile.ParseRedirects(c.Message) {
			out = append(out, apisv1.TypeRedirect{Kind: r.Kind, Type: r.Type, RedirectedTo: r.ReplacedBy, Denied: r.Denied})
		}
	}
	return out
}

// dependenciesOf is what the Application's components depend on: its
// status.dependencies, or, where KubeVela leaves that out (it predates the field,
// or the Application has none), the dependsOn and inputs of the deployed spec. An
// optional field that does not decode is left out rather than failing the status,
// and with it every environment listed alongside.
func dependenciesOf(obj *unstructured.Unstructured, status map[string]interface{}) []apisv1.ComponentDependency {
	if reported, ok := status["dependencies"]; ok {
		var deps struct {
			Dependencies []apisv1.ComponentDependency `json:"dependencies"`
		}
		err := runtime.DefaultUnstructuredConverter.FromUnstructured(map[string]interface{}{"dependencies": reported}, &deps)
		if err == nil {
			return deps.Dependencies
		}
		klog.Warningf("ignoring status.dependencies of application %s/%s: %v", obj.GetNamespace(), obj.GetName(), err)
	}
	spec, _ := obj.Object["spec"].(map[string]interface{})
	if spec == nil {
		return nil
	}
	var deployed struct {
		Components []struct {
			Name      string   `json:"name"`
			DependsOn []string `json:"dependsOn"`
			Inputs    []struct {
				From string `json:"from"`
			} `json:"inputs"`
			Outputs []struct {
				Name string `json:"name"`
			} `json:"outputs"`
		} `json:"components"`
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &deployed); err != nil {
		klog.Warningf("ignoring the components of application %s/%s: %v", obj.GetNamespace(), obj.GetName(), err)
		return nil
	}
	outputOwner := map[string]string{}
	for _, c := range deployed.Components {
		for _, o := range c.Outputs {
			outputOwner[o.Name] = c.Name
		}
	}
	seen := map[apisv1.ComponentDependency]bool{}
	var out []apisv1.ComponentDependency
	add := func(d apisv1.ComponentDependency) {
		if d.DependsOn != "" && d.DependsOn != d.Component && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, c := range deployed.Components {
		for _, d := range c.DependsOn {
			add(apisv1.ComponentDependency{Component: c.Name, DependsOn: d, Source: "dependsOn"})
		}
		for _, in := range c.Inputs {
			add(apisv1.ComponentDependency{Component: c.Name, DependsOn: outputOwner[in.From], Source: "inputs"})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Component != b.Component {
			return a.Component < b.Component
		}
		if a.DependsOn != b.DependsOn {
			return a.DependsOn < b.DependsOn
		}
		return a.Source < b.Source
	})
	return out
}

// GetApplicationStatusFromAllEnvs get applications status from all envs
func (c *applicationServiceImpl) GetApplicationStatusFromAllEnvs(ctx context.Context, appmodel *model.Application) ([]*apisv1.ApplicationStatusResponse, error) {
	envBindings, err := c.EnvBindingService.GetEnvBindings(ctx, appmodel)
	if err != nil {
		return nil, err
	}
	var res []*apisv1.ApplicationStatusResponse
	for _, eb := range envBindings {
		env, err := c.EnvService.GetEnv(ctx, eb.Name)
		if err != nil {
			return nil, err
		}
		status, err := c.applicationStatus(ctx, env.Namespace, eb.AppDeployName)
		if err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return nil, err
		}
		res = append(res, &apisv1.ApplicationStatusResponse{EnvName: env.Name, Status: status})
	}

	return res, nil
}

// GetApplicationStatus get application CR from controller cluster
func (c *applicationServiceImpl) GetApplicationCRInEnv(ctx context.Context, appmodel *model.Application, envName string) (*v1beta1.Application, error) {
	var app v1beta1.Application
	env, err := c.EnvService.GetEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	envBinding, err := c.EnvBindingService.GetEnvBinding(ctx, appmodel, envName)
	if err != nil {
		return nil, err
	}
	err = c.KubeClient.Get(ctx, types.NamespacedName{Namespace: env.Namespace, Name: envBinding.AppDeployName}, &app)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &app, nil
}

// GetApplicationCR get application CR in cluster
func (c *applicationServiceImpl) GetApplicationCR(ctx context.Context, appModel *model.Application) ([]v1beta1.Application, error) {
	var apps []v1beta1.Application
	envbindings, err := c.EnvBindingService.GetEnvBindings(ctx, appModel)
	if err != nil {
		return nil, err
	}
	for _, env := range envbindings {
		var app v1beta1.Application
		err := c.KubeClient.Get(ctx, types.NamespacedName{Namespace: env.AppDeployNamespace, Name: env.AppDeployName}, &app)
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, err
		}
		if err == nil {
			apps = append(apps, app)
		}
	}
	return apps, nil
}

// PublishApplicationTemplate publish appUtil template
func (c *applicationServiceImpl) PublishApplicationTemplate(_ context.Context, _ *model.Application) (*apisv1.ApplicationTemplateBase, error) {
	// TODO:
	return nil, nil
}

// CreateApplication create application
func (c *applicationServiceImpl) CreateApplication(ctx context.Context, req apisv1.CreateApplicationRequest) (*apisv1.ApplicationBase, error) {
	if err := requireAuthorizedProject(ctx, req.Project); err != nil {
		return nil, err
	}
	if req.WorkflowMode != "" && req.WorkflowMode != "StepByStep" && req.WorkflowMode != "DAG" {
		return nil, bcode.ErrWorkflowMode
	}
	application := model.Application{
		Name:        req.Name,
		Alias:       req.Alias,
		Description: req.Description,
		Icon:        req.Icon,
		Labels:      req.Labels,
		Annotations: req.Annotations,
	}
	// check appUtil name.
	exist, err := c.Store.IsExist(ctx, &application)
	if err != nil {
		klog.Errorf("check application name is exist failure %s", err.Error())
		return nil, bcode.ErrApplicationExist
	}
	if exist {
		return nil, bcode.ErrApplicationExist
	}
	// check project
	project, err := c.ProjectService.DetailProject(ctx, req.Project)
	if err != nil {
		return nil, bcode.ErrProjectIsNotExist
	}
	application.Project = project.Name

	if req.Component != nil {
		_, err = c.createComponent(ctx, &application, *req.Component, true)
		if err != nil {
			return nil, err
		}
	}

	// build-in create env binding, it must after component added
	if len(req.EnvBinding) > 0 {
		err := c.saveApplicationEnvBinding(ctx, application, req.EnvBinding)
		if err != nil {
			return nil, err
		}
		if err := c.setEnvWorkflowMode(ctx, &application, req.EnvBinding, req.WorkflowMode); err != nil {
			return nil, err
		}
		// For the custom payload, no need assign the component name
		if _, err := c.CreateApplicationTrigger(ctx, &application, apisv1.CreateApplicationTriggerRequest{
			Name:         fmt.Sprintf("%s-%s", application.Name, "default"),
			PayloadType:  model.PayloadTypeCustom,
			Type:         apisv1.TriggerTypeWebhook,
			WorkflowName: repository.ConvertWorkflowName(req.EnvBinding[0].Name),
		}); err != nil {
			return nil, err
		}
	}
	// add application to db.
	if err := c.Store.Add(ctx, &application); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrApplicationExist
		}
		return nil, err
	}
	// render appUtil base info.
	base := assembler.ConvertAppModelToBase(&application, []*apisv1.ProjectBase{project})
	return base, nil
}

// CreateApplicationTrigger create application trigger
func (c *applicationServiceImpl) CreateApplicationTrigger(ctx context.Context, app *model.Application, req apisv1.CreateApplicationTriggerRequest) (*apisv1.ApplicationTriggerBase, error) {
	// checking the workflow
	_, err := c.WorkflowService.GetWorkflow(ctx, app, req.WorkflowName)
	if err != nil {
		return nil, err
	}
	if req.ComponentName != "" {
		_, err := c.GetApplicationComponent(ctx, app, req.ComponentName)
		if err != nil {
			return nil, err
		}
	}

	trigger := &model.ApplicationTrigger{
		AppPrimaryKey: app.Name,
		WorkflowName:  req.WorkflowName,
		Name:          req.Name,
		Alias:         req.Alias,
		Description:   req.Description,
		Type:          req.Type,
		PayloadType:   req.PayloadType,
		ComponentName: req.ComponentName,
		Registry:      req.Registry,
		Token:         genWebhookToken(),
	}
	if err := c.Store.Add(ctx, trigger); err != nil {
		klog.Errorf("failed to create application trigger, %s", err.Error())
		return nil, err
	}

	return assembler.ConvertTrigger2DTO(*trigger), nil
}

// DeleteApplicationTrigger delete application trigger
func (c *applicationServiceImpl) DeleteApplicationTrigger(ctx context.Context, app *model.Application, token string) error {
	trigger := model.ApplicationTrigger{
		AppPrimaryKey: app.PrimaryKey(),
		Token:         token,
	}
	if err := c.Store.Delete(ctx, &trigger); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrApplicationTriggerNotExist
		}
		klog.Warningf("delete appUtil trigger failure %s", err.Error())
		return err
	}
	return nil
}

// UpdateApplicationTrigger update application trigger
func (c *applicationServiceImpl) UpdateApplicationTrigger(ctx context.Context, app *model.Application, token string, req apisv1.UpdateApplicationTriggerRequest) (*apisv1.ApplicationTriggerBase, error) {
	trigger := model.ApplicationTrigger{
		AppPrimaryKey: app.PrimaryKey(),
		Token:         token,
	}
	if err := c.Store.Get(ctx, &trigger); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrApplicationTriggerNotExist
		}
		klog.Warningf("get appUtil trigger failure %s", err.Error())
		return nil, err
	}
	// checking the workflow
	_, err := c.WorkflowService.GetWorkflow(ctx, app, req.WorkflowName)
	if err != nil {
		return nil, err
	}
	if req.ComponentName != "" {
		_, err := c.GetApplicationComponent(ctx, app, req.ComponentName)
		if err != nil {
			return nil, err
		}
	}
	trigger.Alias = req.Alias
	trigger.ComponentName = req.ComponentName
	trigger.Description = req.Description
	trigger.WorkflowName = req.WorkflowName
	trigger.Registry = req.Registry
	trigger.PayloadType = req.PayloadType
	if err := c.Store.Put(ctx, &trigger); err != nil {
		return nil, err
	}
	return assembler.ConvertTrigger2DTO(trigger), nil
}

// ListApplicationTrigger list application triggers
func (c *applicationServiceImpl) ListApplicationTriggers(ctx context.Context, app *model.Application) ([]*apisv1.ApplicationTriggerBase, error) {
	trigger := &model.ApplicationTrigger{
		AppPrimaryKey: app.Name,
	}
	triggers, err := c.Store.List(ctx, trigger, &datastore.ListOptions{
		SortBy: []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}}},
	)
	if err != nil {
		klog.Errorf("failed to list application triggers, %s", err.Error())
		return nil, err
	}

	resp := []*apisv1.ApplicationTriggerBase{}
	for _, raw := range triggers {
		trigger, ok := raw.(*model.ApplicationTrigger)
		if ok {
			resp = append(resp, &apisv1.ApplicationTriggerBase{
				WorkflowName:  trigger.WorkflowName,
				Name:          trigger.Name,
				Alias:         trigger.Alias,
				Description:   trigger.Description,
				Type:          trigger.Type,
				PayloadType:   trigger.PayloadType,
				Token:         trigger.Token,
				UpdateTime:    trigger.UpdateTime,
				CreateTime:    trigger.CreateTime,
				ComponentName: trigger.ComponentName,
			})
		}
	}
	return resp, nil
}

// setEnvWorkflowMode sets the mode of the workflows created for an
// application's env bindings; none is set for an empty mode.
func (c *applicationServiceImpl) setEnvWorkflowMode(ctx context.Context, app *model.Application, envs []*apisv1.EnvBinding, mode string) error {
	if mode == "" {
		return nil
	}
	for _, env := range envs {
		wf := &model.Workflow{Name: repository.ConvertWorkflowName(env.Name), AppPrimaryKey: app.PrimaryKey()}
		if err := c.Store.Get(ctx, wf); err != nil {
			return err
		}
		wf.Mode.Steps = wfTypesv1alpha1.WorkflowMode(mode)
		if err := c.Store.Put(ctx, wf); err != nil {
			return err
		}
	}
	return nil
}

func (c *applicationServiceImpl) saveApplicationEnvBinding(ctx context.Context, app model.Application, envBindings []*apisv1.EnvBinding) error {
	err := c.EnvBindingService.BatchCreateEnvBinding(ctx, &app, envBindings)
	if err != nil {
		return err
	}
	return nil
}

func (c *applicationServiceImpl) UpdateApplication(ctx context.Context, app *model.Application, req apisv1.UpdateApplicationRequest) (*apisv1.ApplicationBase, error) {
	var project *apisv1.ProjectBase
	if app.Project != "" {
		var err error
		project, err = c.ProjectService.DetailProject(ctx, app.Project)
		if err != nil {
			return nil, bcode.ErrProjectIsNotExist
		}
	}
	app.Alias = req.Alias
	app.Description = req.Description
	app.Annotations = req.Annotations

	// Some built-in labels can not be updated
	if app.Labels != nil && req.Labels != nil {
		if _, exist := app.Labels[model.LabelSyncNamespace]; exist {
			req.Labels[model.LabelSyncNamespace] = app.Labels[model.LabelSyncNamespace]
		}

		if _, exist := app.Labels[velatypes.LabelSourceOfTruth]; exist {
			req.Labels[velatypes.LabelSourceOfTruth] = app.Labels[velatypes.LabelSourceOfTruth]
		}

		if _, exist := app.Labels[model.LabelSyncGeneration]; exist {
			req.Labels[model.LabelSyncGeneration] = app.Labels[model.LabelSyncGeneration]
		}
	}
	app.Labels = req.Labels
	app.Icon = req.Icon
	if err := c.Store.Put(ctx, app); err != nil {
		return nil, err
	}
	return assembler.ConvertAppModelToBase(app, []*apisv1.ProjectBase{project}), nil
}

// ListRecords list application record
func (c *applicationServiceImpl) ListRecords(ctx context.Context, appName string) (*apisv1.ListWorkflowRecordsResponse, error) {
	var record = model.WorkflowRecord{
		AppPrimaryKey: appName,
		Finished:      model.UnFinished,
	}
	records, err := c.Store.List(ctx, &record, &datastore.ListOptions{SortBy: []datastore.SortOption{
		{Key: keyCreateTime, Order: datastore.SortOrderDescending},
	}})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		record.Finished = model.Finished
		records, err = c.Store.List(ctx, &record, &datastore.ListOptions{
			Page:     1,
			PageSize: 1,
			SortBy:   []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}},
		})
		if err != nil {
			return nil, err
		}
	}
	resp := &apisv1.ListWorkflowRecordsResponse{
		Records: []apisv1.WorkflowRecord{},
	}
	for _, raw := range records {
		record, ok := raw.(*model.WorkflowRecord)
		if ok {
			resp.Records = append(resp.Records, *assembler.ConvertFromRecordModel(record))
		}
	}
	resp.Total = int64(len(records))

	return resp, nil
}

func (c *applicationServiceImpl) ListComponents(ctx context.Context, app *model.Application, _ apisv1.ListApplicationComponentOptions) ([]*apisv1.ComponentBase, error) {
	var component = model.ApplicationComponent{
		AppPrimaryKey: app.PrimaryKey(),
	}
	components, err := c.Store.List(ctx, &component, &datastore.ListOptions{SortBy: []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}}})
	if err != nil {
		return nil, err
	}

	var list []*apisv1.ComponentBase
	var main *apisv1.ComponentBase
	for _, component := range components {
		pm := component.(*model.ApplicationComponent)
		if !pm.Main {
			list = append(list, assembler.ConvertComponentModelToBase(pm))
		} else {
			main = assembler.ConvertComponentModelToBase(pm)
		}
	}
	// the main component must be first
	if main != nil {
		list = append([]*apisv1.ComponentBase{main}, list...)
	}
	return list, nil
}

// DetailComponent detail appUtil component
func (c *applicationServiceImpl) DetailComponent(ctx context.Context, app *model.Application, compName string) (*apisv1.DetailComponentResponse, error) {
	var component = model.ApplicationComponent{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          compName,
	}
	err := c.Store.Get(ctx, &component)
	if err != nil {
		return nil, err
	}
	var cd v1beta1.ComponentDefinition
	if def, err := c.componentDefinition(ctx, app, component.Type); err != nil {
		klog.Warningf("component definition %s get failure. %s", pkgUtils.Sanitize(component.Type), err.Error())
	} else {
		cd = *def
	}

	return &apisv1.DetailComponentResponse{
		ApplicationComponent: component,
		Definition:           cd.Spec,
	}, nil
}

// ListPolicies list application policies
func (c *applicationServiceImpl) ListPolicies(ctx context.Context, app *model.Application) ([]*apisv1.PolicyBase, error) {
	policies, err := repository.ListApplicationPolicies(ctx, c.Store, app)
	if err != nil {
		return nil, err
	}
	var list []*apisv1.PolicyBase
	for _, policy := range policies {
		list = append(list, assembler.ConvertPolicyModelToBase(policy))
	}
	return list, nil
}

// DetailPolicy detail appUtil policy
func (c *applicationServiceImpl) DetailPolicy(ctx context.Context, app *model.Application, policyName string) (*apisv1.DetailPolicyResponse, error) {
	var policy = model.ApplicationPolicy{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          policyName,
	}
	err := c.Store.Get(ctx, &policy)
	if err != nil {
		return nil, err
	}
	wlb, err := c.findAllBindingPolicyWorkflowStep(ctx, app, policyName)
	if err != nil {
		return nil, err
	}
	return &apisv1.DetailPolicyResponse{
		PolicyBase:             *assembler.ConvertPolicyModelToBase(&policy),
		WorkflowPolicyBindings: wlb,
	}, nil
}

// Deploy deploys appUtil to cluster
// means to render oam application config and apply to cluster.
// An event record is generated for each deploy.
func (c *applicationServiceImpl) Deploy(ctx context.Context, app *model.Application, req apisv1.ApplicationDeployRequest) (*apisv1.ApplicationDeployResponse, error) {
	var userName string
	if user := ctx.Value(&apisv1.CtxKeyUser); user != nil {
		if u, ok := user.(string); ok {
			userName = u
		}
	}

	// TODO: rollback to handle all the error case
	// step1: Render oam application
	version := utils.GenerateVersion("")
	oamApp, err := c.renderOAMApplication(ctx, app, req.WorkflowName, "", version)
	if err != nil {
		return nil, err
	}
	workflow, err := c.WorkflowService.GetWorkflow(ctx, app, oamApp.Annotations[oam.AnnotationWorkflowName])
	if err != nil {
		return nil, err
	}
	if oamApp, err = c.placeOnEnvTargets(ctx, app, oamApp, workflow.EnvName, req.WorkflowName, version); err != nil {
		return nil, err
	}
	configByte, _ := yaml.Marshal(oamApp)

	// step2: check and create application revision
	if !req.Force {
		var lastVersion = model.ApplicationRevision{
			AppPrimaryKey: app.PrimaryKey(),
			EnvName:       workflow.EnvName,
		}
		list, err := c.Store.List(ctx, &lastVersion, &datastore.ListOptions{
			PageSize: 1, Page: 1, SortBy: []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}}})
		if err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
			klog.Errorf("query appUtil latest revision failure %s", err.Error())
			return nil, bcode.ErrDeployConflict
		}
		if len(list) > 0 {
			revision := list[0].(*model.ApplicationRevision)
			var status string
			if revision.Status == model.RevisionStatusRollback {
				rollbackRevision := &model.ApplicationRevision{
					AppPrimaryKey: revision.AppPrimaryKey,
					Version:       revision.RollbackVersion,
				}
				if err := c.Store.Get(ctx, rollbackRevision); err == nil {
					status = rollbackRevision.Status
				}
			} else {
				status = revision.Status
			}
			if status != model.RevisionStatusComplete && status != model.RevisionStatusTerminated && status != model.RevisionStatusFail {
				klog.Warningf("last appUtil revision can not complete %s/%s,the current status is %s", list[0].(*model.ApplicationRevision).AppPrimaryKey, list[0].(*model.ApplicationRevision).Version, status)
				return nil, bcode.ErrDeployConflict
			}
		}
	}

	var appRevision = &model.ApplicationRevision{
		AppPrimaryKey: app.PrimaryKey(),
		Version:       version,
		// Setting it when syncing the workflow status
		RevisionCRName: "",
		ApplyAppConfig: string(configByte),
		Status:         model.RevisionStatusInit,
		DeployUser:     userName,
		Note:           req.Note,
		TriggerType:    req.TriggerType,
		WorkflowName:   oamApp.Annotations[oam.AnnotationWorkflowName],
		EnvName:        workflow.EnvName,
		CodeInfo:       req.CodeInfo,
		ImageInfo:      req.ImageInfo,
	}
	if err := c.Store.Add(ctx, appRevision); err != nil {
		return nil, err
	}
	// step3: check and create namespace
	var namespace corev1.Namespace
	if err := c.KubeClient.Get(ctx, types.NamespacedName{Name: oamApp.Namespace}, &namespace); apierrors.IsNotFound(err) {
		namespace.Name = oamApp.Namespace
		if err := c.KubeClient.Create(ctx, &namespace); err != nil {
			klog.Errorf("auto create namespace failure %s", err.Error())
			return nil, bcode.ErrCreateNamespace
		}
	}
	// step4: apply to controller cluster
	applyCtx, warnings := clients.WithWarnings(ctx)
	err = c.Apply.Apply(applyCtx, oamApp)
	if err != nil {
		appRevision.Status = model.RevisionStatusFail
		appRevision.Reason = err.Error()
		if err := c.Store.Put(ctx, appRevision); err != nil {
			klog.Warningf("update deploy event failure %s", err.Error())
		}

		klog.Errorf("deploy appUtil %s failure %s", app.PrimaryKey(), err.Error())
		return nil, deployApplyError(err)
	}

	if err := c.recordDeployedGeneration(ctx, oamApp); err != nil {
		klog.Warningf("failed to record the deployed generation of %s: %s", app.PrimaryKey(), err.Error())
	}

	// step5: create workflow record
	record, err := c.WorkflowService.CreateWorkflowRecord(ctx, app, oamApp, workflow)
	if err != nil {
		klog.Warningf("create workflow record failure %s", err.Error())
	}

	// step6: update appUtil revision status
	appRevision.Status = model.RevisionStatusRunning
	if err := c.Store.Put(ctx, appRevision); err != nil {
		klog.Warningf("update appUtil revision failure %s", err.Error())
	}

	// step7: change the source of trust
	if app.Labels == nil {
		app.Labels = make(map[string]string)
	}
	app.Labels[velatypes.LabelSourceOfTruth] = velatypes.FromUX
	if err := c.Store.Put(ctx, app); err != nil {
		klog.Warningf("failed to update appUtil %s", err.Error())
	}

	res := &apisv1.ApplicationDeployResponse{
		ApplicationRevisionBase: c.convertRevisionModelToBase(ctx, appRevision),
		Warnings:                warnings.List(),
	}
	if record != nil {
		res.WorkflowRecord = assembler.ConvertFromRecordModel(record).WorkflowRecordBase
	}

	return res, nil
}

// deployApplyError is the error a deploy reports when the Application cannot be
// applied. When the API server refuses it, as an admission webhook does over a
// restricted type or an exceeded quota, its reason is the user's to see.
// KubeVela's Application webhook refuses with a Bad Request.
func deployApplyError(err error) error {
	var status apierrors.APIStatus
	if (apierrors.IsBadRequest(err) || apierrors.IsForbidden(err) || apierrors.IsInvalid(err)) && errors.As(err, &status) {
		return bcode.ErrDeployApplyFail.SetMessage(status.Status().Message)
	}
	return bcode.ErrDeployApplyFail
}

func (c *applicationServiceImpl) renderOAMApplication(ctx context.Context, appModel *model.Application, reqWorkflowName, envName, version string) (*v1beta1.Application, error) {
	// Priority 1 uses the requested workflow as release .
	// Priority 2 uses the default workflow as release .
	var workflow *model.Workflow
	var err error
	if reqWorkflowName != "" {
		workflow, err = c.WorkflowService.GetWorkflow(ctx, appModel, reqWorkflowName)
		if err != nil {
			return nil, err
		}
	} else {
		workflow, err = c.WorkflowService.GetApplicationDefaultWorkflow(ctx, appModel)
		if err != nil && !errors.Is(err, bcode.ErrWorkflowNoDefault) {
			return nil, err
		}
	}
	if workflow != nil && envName == "" {
		envName = workflow.EnvName
	}

	env, err := c.EnvService.GetEnv(ctx, envName)
	if err != nil {
		return nil, fmt.Errorf("failed to load the environment: %w", err)
	}

	envbinding, err := c.EnvBindingService.GetEnvBinding(ctx, appModel, envName)
	if err != nil {
		return nil, fmt.Errorf("failed to load the env binding: %w", err)
	}
	labels := make(map[string]string)
	for key, value := range appModel.Labels {
		labels[key] = value
	}
	labels[oam.AnnotationAppName] = appModel.Name
	// To take over the application
	labels[velatypes.LabelSourceOfTruth] = velatypes.FromUX

	deployAppName := envbinding.AppDeployName
	if deployAppName == "" {
		deployAppName = appModel.Name
	}
	var application = &v1beta1.Application{
		TypeMeta: metav1.TypeMeta{
			Kind:       "Application",
			APIVersion: "core.oam.dev/v1beta1",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      deployAppName,
			Namespace: env.Namespace,
			Labels:    labels,
			Annotations: map[string]string{
				oam.AnnotationDeployVersion: version,
				// publish version is the identifier of workflow record
				oam.AnnotationPublishVersion: utils.GenerateVersion(reqWorkflowName),
				oam.AnnotationAppName:        appModel.Name,
				oam.AnnotationAppAlias:       appModel.Alias,
			},
		},
	}

	for key, value := range appModel.Annotations {
		if _, exists := application.Annotations[key]; !exists {
			application.Annotations[key] = value
		}
	}

	originalApp := &v1beta1.Application{}
	if err := c.KubeClient.Get(ctx, types.NamespacedName{
		Name:      deployAppName,
		Namespace: env.Namespace,
	}, originalApp); err == nil {
		application.ResourceVersion = originalApp.ResourceVersion
		keepLiveReconciliation(application, originalApp)
	}

	var component = model.ApplicationComponent{
		AppPrimaryKey: appModel.PrimaryKey(),
	}
	components, err := c.Store.List(ctx, &component, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	if err != nil || len(components) == 0 {
		return nil, bcode.ErrNoComponent
	}

	// query the policies for this environment
	policies, err := repository.ListApplicationCommonPolicies(ctx, c.Store, appModel)
	if err != nil {
		return nil, err
	}
	envPolicies, err := repository.ListApplicationEnvPolicies(ctx, c.Store, appModel, env.Name)
	if err != nil {
		return nil, err
	}
	policies = append(policies, envPolicies...)

	for _, entity := range components {
		component := entity.(*model.ApplicationComponent)
		var traits []common.ApplicationTrait
		for _, trait := range component.Traits {
			aTrait := common.ApplicationTrait{
				Type: trait.Type,
			}
			if trait.Properties != nil {
				aTrait.Properties = trait.Properties.RawExtension()
			}
			traits = append(traits, aTrait)
		}
		bc := common.ApplicationComponent{
			Name:             component.Name,
			Type:             component.Type,
			ExternalRevision: component.ExternalRevision,
			DependsOn:        component.DependsOn,
			Inputs:           component.Inputs,
			Outputs:          component.Outputs,
			Traits:           traits,
			Scopes:           component.Scopes,
			Properties:       component.Properties.RawExtension(),
		}
		if component.Properties != nil {
			bc.Properties = component.Properties.RawExtension()
		}
		application.Spec.Components = append(application.Spec.Components, bc)
	}

	for _, policy := range policies {
		appPolicy := v1beta1.AppPolicy{
			Name: policy.Name,
			Type: policy.Type,
		}
		if policy.Properties != nil {
			appPolicy.Properties = policy.Properties.RawExtension()
		}
		application.Spec.Policies = append(application.Spec.Policies, appPolicy)
	}
	application.Spec.Sources = appModel.Sources
	if workflow != nil {
		application.Annotations[oam.AnnotationWorkflowName] = workflow.Name
		application.Spec.Workflow = applicationWorkflowSpec(workflow)
	}
	return application, nil
}

// placeOnEnvTargets returns the Application to deploy, placed on its env's targets. An app from the cluster deploys
// where its own spec says; any other goes to its env's targets, never to the hub by default.
func (c *applicationServiceImpl) placeOnEnvTargets(ctx context.Context, app *model.Application, oamApp *v1beta1.Application, envName, workflowName, version string) (*v1beta1.Application, error) {
	if app.FromCluster() || placed(oamApp) {
		return oamApp, nil
	}
	env, err := c.EnvService.GetEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	if len(env.Targets) == 0 {
		return nil, bcode.ErrEnvNoTargets
	}
	// The env's workflow was made before it had targets.
	if err := repository.UpdateEnvWorkflow(ctx, c.KubeClient, c.Store, app, env); err != nil {
		return nil, err
	}
	if oamApp, err = c.renderOAMApplication(ctx, app, workflowName, "", version); err != nil {
		return nil, err
	}
	if !placed(oamApp) {
		return nil, bcode.ErrAppNotPlaced
	}
	return oamApp, nil
}

// placed reports whether an Application says where it goes: KubeVela deploys one with no topology or env-binding
// policy to the hub.
func placed(app *v1beta1.Application) bool {
	for _, p := range app.Spec.Policies {
		if p.Type == v1alpha1.TopologyPolicyType || p.Type == v1alpha1.EnvBindingPolicyType {
			return true
		}
	}
	return false
}

// applicationWorkflowSpec is the workflow an Application runs: a ref to a
// shared Workflow, with a mode only if this one sets it (KubeVela then takes
// the shared one's), or its own steps and mode. KubeVela refuses both.
func applicationWorkflowSpec(workflow *model.Workflow) *v1beta1.Workflow {
	if workflow.Ref != "" {
		spec := &v1beta1.Workflow{Ref: workflow.Ref}
		if workflow.Mode.Steps != "" || workflow.Mode.SubSteps != "" {
			mode := workflow.Mode
			spec.Mode = &mode
		}
		return spec
	}
	mode := workflow.Mode
	return &v1beta1.Workflow{Steps: workflowStepSpecs(workflow.Steps), Mode: &mode}
}

// workflowStepSpecs is steps as a Workflow resource holds them.
func workflowStepSpecs(steps []model.WorkflowStep) []wfTypesv1alpha1.WorkflowStep {
	var specs []wfTypesv1alpha1.WorkflowStep
	for _, step := range steps {
		spec := wfTypesv1alpha1.WorkflowStep{
			WorkflowStepBase: convertWorkflowModel2WorkflowSpec(step.WorkflowStepBase),
		}
		spec.Mode = step.Mode
		spec.ForEach = step.ForEach
		for _, subStep := range step.SubSteps {
			spec.SubSteps = append(spec.SubSteps, convertWorkflowModel2WorkflowSpec(subStep))
		}
		specs = append(specs, spec)
	}
	return specs
}

func convertWorkflowModel2WorkflowSpec(step model.WorkflowStepBase) wfTypesv1alpha1.WorkflowStepBase {
	var workflowStep = wfTypesv1alpha1.WorkflowStepBase{
		Name:      step.Name,
		Type:      step.Type,
		Inputs:    step.Inputs,
		Outputs:   step.Outputs,
		If:        step.If,
		Timeout:   step.Timeout,
		DependsOn: step.DependsOn,
		Meta: &wfTypesv1alpha1.WorkflowStepMeta{
			Alias: step.Alias,
		},
	}
	if step.Properties != nil {
		workflowStep.Properties = step.Properties.RawExtension()
	}
	return workflowStep
}

func (c *applicationServiceImpl) convertRevisionModelToBase(ctx context.Context, revision *model.ApplicationRevision) apisv1.ApplicationRevisionBase {
	var deployUser *model.User
	if revision.DeployUser != "" {
		deployUser, _ = c.UserService.GetUser(ctx, revision.DeployUser)
	}
	return assembler.ConvertRevisionModelToBase(revision, deployUser)
}

// DeleteApplication delete application
func (c *applicationServiceImpl) DeleteApplication(ctx context.Context, app *model.Application) error {
	crs, err := c.GetApplicationCR(ctx, app)
	if err != nil {
		return err
	}
	if len(crs) > 0 {
		return bcode.ErrApplicationRefusedDelete
	}
	// query all components to deleted
	components, err := c.ListComponents(ctx, app, apisv1.ListApplicationComponentOptions{})
	if err != nil {
		return err
	}
	// query all policies to deleted
	policies, err := c.ListPolicies(ctx, app)
	if err != nil {
		return err
	}

	var revision = model.ApplicationRevision{
		AppPrimaryKey: app.PrimaryKey(),
	}
	revisions, err := c.Store.List(ctx, &revision, &datastore.ListOptions{})
	if err != nil {
		return err
	}

	triggers, err := c.ListApplicationTriggers(ctx, app)
	if err != nil {
		return err
	}

	// delete workflow
	if err := c.WorkflowService.DeleteWorkflowByApp(ctx, app); err != nil && !errors.Is(err, bcode.ErrWorkflowNotExist) {
		klog.Errorf("delete workflow %s failure %s", app.Name, err.Error())
	}

	for _, component := range components {
		err := c.Store.Delete(ctx, &model.ApplicationComponent{AppPrimaryKey: app.PrimaryKey(), Name: component.Name})
		if err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
			klog.Errorf("delete component %s in appUtil %s failure %s", component.Name, app.Name, err.Error())
		}
	}

	for _, policy := range policies {
		err := c.Store.Delete(ctx, &model.ApplicationPolicy{AppPrimaryKey: app.PrimaryKey(), Name: policy.Name})
		if err != nil && errors.Is(err, datastore.ErrRecordNotExist) {
			klog.Errorf("delete policy %s in appUtil %s failure %s", policy.Name, app.Name, err.Error())
		}
	}

	for _, entity := range revisions {
		revision := entity.(*model.ApplicationRevision)
		if err := c.Store.Delete(ctx, &model.ApplicationRevision{AppPrimaryKey: app.PrimaryKey(), Version: revision.Version}); err != nil {
			klog.Errorf("delete revision %s in appUtil %s failure %s", revision.Version, app.Name, err.Error())
		}
	}

	for _, trigger := range triggers {
		if err := c.Store.Delete(ctx, &model.ApplicationTrigger{AppPrimaryKey: app.PrimaryKey(), Name: trigger.Name, Token: trigger.Token}); err != nil {
			klog.Errorf("delete trigger %s in appUtil %s failure %s", trigger.Name, app.Name, err.Error())
		}
	}

	if err := c.EnvBindingService.BatchDeleteEnvBinding(ctx, app); err != nil {
		klog.Errorf("delete envbindings in appUtil %s failure %s", app.Name, err.Error())
	}

	return c.Store.Delete(ctx, app)
}

func (c *applicationServiceImpl) GetApplicationComponent(ctx context.Context, app *model.Application, componentName string) (*model.ApplicationComponent, error) {
	var component = model.ApplicationComponent{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          componentName,
	}
	err := c.Store.Get(ctx, &component)
	if err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrApplicationComponentNotExist
		}
		return nil, err
	}
	return &component, nil
}

func (c *applicationServiceImpl) UpdateComponent(ctx context.Context, app *model.Application, component *model.ApplicationComponent, req apisv1.UpdateApplicationComponentRequest) (*apisv1.ComponentBase, error) {
	if req.Alias != nil {
		component.Alias = *req.Alias
	}
	if req.Description != nil {
		component.Description = *req.Description
	}
	if req.DependsOn != nil {
		deps := componentDeps{name: component.Name, dependsOn: *req.DependsOn, inputs: component.Inputs, outputs: component.Outputs}
		if err := c.checkDependsOn(ctx, component.AppPrimaryKey, deps, true); err != nil {
			return nil, err
		}
		component.DependsOn = *req.DependsOn
	}
	if req.Icon != nil {
		component.Icon = *req.Icon
	}
	if req.Labels != nil {
		component.Labels = *req.Labels
	}
	if req.UseType != nil {
		if _, err := c.componentDefinition(ctx, app, *req.UseType); err != nil {
			klog.Warningf("component definition %s get failure. %s", pkgUtils.Sanitize(*req.UseType), err.Error())
			return nil, bcode.ErrComponentTypeNotSupport
		}
		component.Type = *req.UseType
	}
	if req.Properties != nil {
		properties, err := model.NewJSONStructByString(*req.Properties)
		if err != nil {
			return nil, bcode.ErrInvalidProperties
		}
		component.Properties = properties
	}
	if err := c.Store.Put(ctx, component); err != nil {
		return nil, err
	}
	return assembler.ConvertComponentModelToBase(component), nil
}

func (c *applicationServiceImpl) createComponent(ctx context.Context, app *model.Application, com apisv1.CreateComponentRequest, main bool) (*apisv1.ComponentBase, error) {
	deps := componentDeps{name: com.Name, dependsOn: com.DependsOn, inputs: com.Inputs, outputs: com.Outputs}
	if err := c.checkDependsOn(ctx, app.PrimaryKey(), deps, false); err != nil {
		return nil, err
	}
	cd, err := c.componentDefinition(ctx, app, com.ComponentType)
	if err != nil {
		klog.Warningf("component definition %s get failure. %s", pkgUtils.Sanitize(com.ComponentType), err.Error())
		return nil, bcode.ErrComponentTypeNotSupport
	}
	userName, _ := ctx.Value(&apisv1.CtxKeyUser).(string)
	componentModel := model.ApplicationComponent{
		AppPrimaryKey: app.PrimaryKey(),
		Description:   com.Description,
		Labels:        com.Labels,
		Icon:          com.Icon,
		Creator:       userName,
		Name:          com.Name,
		Type:          com.ComponentType,
		DependsOn:     com.DependsOn,
		Inputs:        com.Inputs,
		Outputs:       com.Outputs,
		Alias:         com.Alias,
		Main:          main,
		WorkloadType:  cd.Spec.Workload,
	}
	var traits []model.ApplicationTrait
	var traitTypes = make(map[string]bool)
	for _, trait := range com.Traits {
		if _, ok := traitTypes[trait.Type]; ok {
			return nil, bcode.ErrTraitAlreadyExist
		}
		traitTypes[trait.Type] = true
		properties, err := model.NewJSONStructByString(trait.Properties)
		if err != nil {
			klog.Errorf("new trait failure,%s", err.Error())
			return nil, bcode.ErrInvalidProperties
		}
		traits = append(traits, model.ApplicationTrait{
			Alias:       trait.Alias,
			Description: trait.Description,
			Type:        trait.Type,
			Properties:  properties,
			CreateTime:  time.Now(),
			UpdateTime:  time.Now(),
		})
	}
	componentModel.Traits = traits
	properties, err := model.NewJSONStructByString(com.Properties)
	if err != nil {
		return nil, bcode.ErrInvalidProperties
	}
	componentModel.Properties = properties
	// create default trait for component
	if len(componentModel.Traits) == 0 {
		c.initCreateDefaultTrait(&componentModel)
	}

	if err := c.Store.Add(ctx, &componentModel); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrApplicationComponentExist
		}
		klog.Warningf("add component for appUtil %s failure %s", pkgUtils.Sanitize(app.PrimaryKey()), err.Error())
		return nil, err
	}
	// update the env workflow, the automatically generated workflow is determined by the component type.
	if err := repository.UpdateAppEnvWorkflow(ctx, c.KubeClient, c.Store, app); err != nil {
		return nil, bcode.ErrEnvBindingUpdateWorkflow
	}

	return assembler.ConvertComponentModelToBase(&componentModel), nil
}

// componentDefinition is the ComponentDefinition a component type names in
// app's project, found where the type picker lists it and KubeVela resolves it:
// the project's namespace, read as VelaUX, then the system namespace, read as
// the user.
func (c *applicationServiceImpl) componentDefinition(ctx context.Context, app *model.Application, typeName string) (*v1beta1.ComponentDefinition, error) {
	name := definitionName(typeName)
	cd := &v1beta1.ComponentDefinition{}
	if app.Project != "" {
		namespace, err := projectNamespace(ctx, c.Store, app.Project)
		if err != nil {
			return nil, err
		}
		err = c.ServerKubeClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, cd)
		if err == nil {
			return cd, nil
		}
		if !apierrors.IsNotFound(err) {
			return nil, err
		}
	}
	if err := c.ServerKubeClient.Get(ctx, types.NamespacedName{Name: name, Namespace: velatypes.DefaultKubeVelaNS}, cd); err != nil {
		return nil, err
	}
	return cd, nil
}

// componentDeps is what a component waits on by its own declarations.
type componentDeps struct {
	name      string
	dependsOn []string
	inputs    wfTypesv1alpha1.StepInputs
	outputs   wfTypesv1alpha1.StepOutputs
}

// checkDependsOn refuses a component's dependencies that KubeVela refuses at
// deploy: depending on itself, or waiting on other components of the
// application keyed appKey in a cycle, by dependsOn or by an input naming
// another component's output. Where knownOnly, a dependsOn must also name a
// component the application has; a component being created may name one not
// added yet.
func (c *applicationServiceImpl) checkDependsOn(ctx context.Context, appKey string, comp componentDeps, knownOnly bool) error {
	for _, dep := range comp.dependsOn {
		if dep == comp.name {
			return bcode.ErrComponentDependsOn.SetMessage(fmt.Sprintf("component %s cannot depend on itself", comp.name))
		}
	}
	entities, err := c.Store.List(ctx, &model.ApplicationComponent{AppPrimaryKey: appKey}, nil)
	if err != nil {
		return err
	}
	all := map[string]componentDeps{}
	for _, entity := range entities {
		stored := entity.(*model.ApplicationComponent)
		all[stored.Name] = componentDeps{name: stored.Name, dependsOn: stored.DependsOn, inputs: stored.Inputs, outputs: stored.Outputs}
	}
	all[comp.name] = comp
	if knownOnly {
		for _, dep := range comp.dependsOn {
			if _, ok := all[dep]; !ok {
				return bcode.ErrComponentDependsOn.SetMessage(fmt.Sprintf("component %s depends on %s, which is not a component of this application", comp.name, dep))
			}
		}
	}
	outputOwner := map[string]string{}
	for _, deps := range all {
		for _, out := range deps.outputs {
			outputOwner[out.Name] = deps.name
		}
	}
	edges := map[string][]string{}
	for _, deps := range all {
		edges[deps.name] = append(edges[deps.name], deps.dependsOn...)
		for _, in := range deps.inputs {
			if owner, ok := outputOwner[in.From]; ok {
				edges[deps.name] = append(edges[deps.name], owner)
			}
		}
	}
	if path := dependsOnPath(edges, edges[comp.name], comp.name, map[string]bool{}); path != nil {
		return bcode.ErrComponentDependsOn.SetMessage("components wait on each other in a cycle: " + strings.Join(append([]string{comp.name}, path...), " -> "))
	}
	return nil
}

// dependsOnPath is a path along edges from one of from to target, target
// last, or nil where there is none.
func dependsOnPath(edges map[string][]string, from []string, target string, seen map[string]bool) []string {
	for _, next := range from {
		if next == target {
			return []string{target}
		}
		if seen[next] {
			continue
		}
		seen[next] = true
		if rest := dependsOnPath(edges, edges[next], target, seen); rest != nil {
			return append([]string{next}, rest...)
		}
	}
	return nil
}

func (c *applicationServiceImpl) CreateComponent(ctx context.Context, app *model.Application, com apisv1.CreateComponentRequest) (*apisv1.ComponentBase, error) {
	return c.createComponent(ctx, app, com, false)
}

func (c *applicationServiceImpl) initCreateDefaultTrait(component *model.ApplicationComponent) {
	replicationTrait := model.ApplicationTrait{
		Alias:       "Set Replicas",
		Type:        "scaler",
		Description: "Adjust the number of application instance.",
		Properties: &model.JSONStruct{
			"replicas": 1,
		},
		CreateTime: time.Now(),
		UpdateTime: time.Now(),
	}
	var initTraits = []model.ApplicationTrait{}
	if component.Type == "webservice" {
		initTraits = append(initTraits, replicationTrait)
	}
	component.Traits = initTraits
}

func (c *applicationServiceImpl) DeleteComponent(ctx context.Context, app *model.Application, component *model.ApplicationComponent) error {
	if component.Main {
		return bcode.ErrApplicationComponentNotAllowDelete
	}
	if err := c.Store.Delete(ctx, component); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrApplicationComponentNotExist
		}
		klog.Warningf("delete appUtil component %s failure %s", app.PrimaryKey(), err.Error())
		return err
	}
	if err := repository.UpdateAppEnvWorkflow(ctx, c.KubeClient, c.Store, app); err != nil {
		return bcode.ErrEnvBindingUpdateWorkflow
	}
	return nil
}

func (c *applicationServiceImpl) CreatePolicy(ctx context.Context, app *model.Application, createPolicy apisv1.CreatePolicyRequest) (*apisv1.PolicyBase, error) {
	userName, _ := ctx.Value(&apisv1.CtxKeyUser).(string)
	policyModel := model.ApplicationPolicy{
		AppPrimaryKey: app.PrimaryKey(),
		Description:   createPolicy.Description,
		Creator:       userName,
		Name:          createPolicy.Name,
		Type:          createPolicy.Type,
		EnvName:       createPolicy.EnvName,
		Alias:         createPolicy.Alias,
	}
	properties, err := model.NewJSONStructByString(createPolicy.Properties)
	if err != nil {
		return nil, bcode.ErrInvalidProperties
	}
	policyModel.Properties = properties
	if err := c.Store.Add(ctx, &policyModel); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrApplicationPolicyExist
		}
		klog.Warningf("add policy for appUtil %s failure %s", app.PrimaryKey(), err.Error())
		return nil, err
	}
	if err = c.handlePolicyBindingWorkflowStep(ctx, app, createPolicy.Name, createPolicy.WorkflowPolicyBindings); err != nil {
		return nil, err
	}
	return assembler.ConvertPolicyModelToBase(&policyModel), nil
}

func (c *applicationServiceImpl) DeletePolicy(ctx context.Context, app *model.Application, policyName string, force bool) error {
	var policy = model.ApplicationPolicy{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          policyName,
	}
	if !force {
		used, err := c.checkPolicyUsedByWorkflow(ctx, app, policyName)
		if err != nil {
			return err
		}
		if used {
			return bcode.ErrApplicationPolicyIsBeingUsed
		}
	}
	if err := c.Store.Delete(ctx, &policy); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrApplicationPolicyNotExist
		}
		klog.Warningf("delete appUtil policy %s failure %s", app.PrimaryKey(), err.Error())
		return err
	}
	return c.handlePolicyBindingWorkflowStep(ctx, app, policyName, nil)
}

func (c *applicationServiceImpl) UpdatePolicy(ctx context.Context, app *model.Application, policyName string, policyUpdate apisv1.UpdatePolicyRequest) (*apisv1.DetailPolicyResponse, error) {
	var policy = model.ApplicationPolicy{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          policyName,
	}
	err := c.Store.Get(ctx, &policy)
	if err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrApplicationPolicyNotExist
		}
		klog.Warningf("update appUtil policy %s failure %s", app.PrimaryKey(), err.Error())
		return nil, err
	}
	policy.Type = policyUpdate.Type
	properties, err := model.NewJSONStructByString(policyUpdate.Properties)
	if err != nil {
		return nil, bcode.ErrInvalidProperties
	}
	policy.Properties = properties
	policy.Description = policyUpdate.Description
	policy.Alias = policyUpdate.Alias
	policy.EnvName = policyUpdate.EnvName

	if err := c.Store.Put(ctx, &policy); err != nil {
		return nil, err
	}
	if err = c.handlePolicyBindingWorkflowStep(ctx, app, policyName, policyUpdate.WorkflowPolicyBindings); err != nil {
		return nil, err
	}
	return &apisv1.DetailPolicyResponse{
		PolicyBase: *assembler.ConvertPolicyModelToBase(&policy),
	}, nil
}

func (c *applicationServiceImpl) CreateApplicationTrait(ctx context.Context, app *model.Application, component *model.ApplicationComponent, req apisv1.CreateApplicationTraitRequest) (*apisv1.ApplicationTrait, error) {
	var comp = model.ApplicationComponent{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          component.Name,
	}
	if err := c.Store.Get(ctx, &comp); err != nil {
		return nil, err
	}
	for _, trait := range comp.Traits {
		if trait.Type == req.Type {
			return nil, bcode.ErrTraitAlreadyExist
		}
	}
	properties, err := model.NewJSONStructByString(req.Properties)
	if err != nil {
		klog.Errorf("new trait failure,%s", err.Error())
		return nil, bcode.ErrInvalidProperties
	}
	trait := model.ApplicationTrait{CreateTime: time.Now(), Type: req.Type, Properties: properties, Alias: req.Alias, Description: req.Description}
	comp.Traits = append(comp.Traits, trait)
	if err := c.Store.Put(ctx, &comp); err != nil {
		return nil, err
	}
	return &apisv1.ApplicationTrait{Type: trait.Type, Properties: properties, Alias: req.Alias, Description: req.Description, CreateTime: trait.CreateTime, UpdateTime: trait.UpdateTime}, nil
}

func (c *applicationServiceImpl) DeleteApplicationTrait(ctx context.Context, app *model.Application, component *model.ApplicationComponent, traitType string) error {
	var comp = model.ApplicationComponent{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          component.Name,
	}
	if err := c.Store.Get(ctx, &comp); err != nil {
		return err
	}
	for i, trait := range comp.Traits {
		if utils.DefinitionTypeKey(trait.Type) == traitType {
			comp.Traits = append(comp.Traits[:i], comp.Traits[i+1:]...)
			return c.Store.Put(ctx, &comp)
		}
	}
	return bcode.ErrTraitNotExist
}

// ListApplicationTraits is a component's traits.
func (c *applicationServiceImpl) ListApplicationTraits(ctx context.Context, app *model.Application, compName string) ([]*apisv1.ApplicationTrait, error) {
	comp := model.ApplicationComponent{AppPrimaryKey: app.PrimaryKey(), Name: compName}
	if err := c.Store.Get(ctx, &comp); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrApplicationComponentNotExist
		}
		return nil, err
	}
	traits := make([]*apisv1.ApplicationTrait, 0, len(comp.Traits))
	for _, t := range comp.Traits {
		traits = append(traits, &apisv1.ApplicationTrait{Type: t.Type, Properties: t.Properties, Alias: t.Alias,
			Description: t.Description, CreateTime: t.CreateTime, UpdateTime: t.UpdateTime})
	}
	return traits, nil
}

// DetailApplicationTrait is a component's trait of one type.
func (c *applicationServiceImpl) DetailApplicationTrait(ctx context.Context, app *model.Application, compName, traitType string) (*apisv1.ApplicationTrait, error) {
	traits, err := c.ListApplicationTraits(ctx, app, compName)
	if err != nil {
		return nil, err
	}
	for _, t := range traits {
		if utils.DefinitionTypeKey(t.Type) == traitType {
			return t, nil
		}
	}
	return nil, bcode.ErrTraitNotExist
}

func (c *applicationServiceImpl) UpdateApplicationTrait(ctx context.Context, app *model.Application, component *model.ApplicationComponent, traitType string, req apisv1.UpdateApplicationTraitRequest) (*apisv1.ApplicationTrait, error) {
	var comp = model.ApplicationComponent{
		AppPrimaryKey: app.PrimaryKey(),
		Name:          component.Name,
	}
	if err := c.Store.Get(ctx, &comp); err != nil {
		return nil, err
	}
	for i, trait := range comp.Traits {
		if utils.DefinitionTypeKey(trait.Type) == traitType {
			properties, err := model.NewJSONStructByString(req.Properties)
			if err != nil {
				klog.Errorf("update trait failure,%s", err.Error())
				return nil, bcode.ErrInvalidProperties
			}
			newType := trait.Type
			if req.UseType != "" && req.UseType != trait.Type {
				for _, other := range comp.Traits {
					if other.Type == req.UseType {
						return nil, bcode.ErrTraitAlreadyExist
					}
				}
				newType = req.UseType
			}
			updatedTrait := model.ApplicationTrait{CreateTime: trait.CreateTime, UpdateTime: time.Now(), Properties: properties, Type: newType, Alias: req.Alias, Description: req.Description}
			comp.Traits[i] = updatedTrait
			if err := c.Store.Put(ctx, &comp); err != nil {
				return nil, err
			}
			return &apisv1.ApplicationTrait{Type: updatedTrait.Type, Properties: properties,
				Alias: updatedTrait.Alias, Description: updatedTrait.Description, CreateTime: updatedTrait.CreateTime, UpdateTime: updatedTrait.UpdateTime}, nil
		}
	}
	return nil, bcode.ErrTraitNotExist
}

func (c *applicationServiceImpl) ListRevisions(ctx context.Context, appName, envName, status string, page, pageSize int) (*apisv1.ListRevisionsResponse, error) {
	var revision = model.ApplicationRevision{
		AppPrimaryKey: appName,
	}
	if envName != "" {
		revision.EnvName = envName
	}
	if status != "" {
		revision.Status = status
	}

	revisions, err := c.Store.List(ctx, &revision, &datastore.ListOptions{
		Page:     page,
		PageSize: pageSize,
		SortBy:   []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}},
	})
	if err != nil {
		return nil, err
	}

	resp := &apisv1.ListRevisionsResponse{
		Revisions: []apisv1.ApplicationRevisionBase{},
	}
	for _, raw := range revisions {
		r, ok := raw.(*model.ApplicationRevision)
		if ok {
			resp.Revisions = append(resp.Revisions, c.convertRevisionModelToBase(ctx, r))
		}
	}
	count, err := c.Store.Count(ctx, &revision, nil)
	if err != nil {
		return nil, err
	}
	resp.Total = count

	return resp, nil
}

func (c *applicationServiceImpl) DetailRevision(ctx context.Context, appName, revisionVersion string) (*apisv1.DetailRevisionResponse, error) {
	var revision = model.ApplicationRevision{
		AppPrimaryKey: appName,
		Version:       revisionVersion,
	}
	if err := c.Store.Get(ctx, &revision); err != nil {
		return nil, err
	}

	resp := &apisv1.DetailRevisionResponse{
		ApplicationRevision: revision,
		DeployUser: apisv1.NameAlias{
			Name: revision.DeployUser,
		},
	}

	if revision.DeployUser != "" {
		deployUser, _ := c.UserService.GetUser(ctx, revision.DeployUser)
		if deployUser != nil {
			resp.DeployUser.Alias = deployUser.Alias
		}
	}

	return resp, nil
}

func (c *applicationServiceImpl) Statistics(ctx context.Context, app *model.Application) (*apisv1.ApplicationStatisticsResponse, error) {
	var targetMap = make(map[string]int)
	envbinding, err := c.EnvBindingService.GetEnvBindings(ctx, app)
	if err != nil {
		klog.Errorf("query appUtil envbinding failure %s", err.Error())
	}
	for _, env := range envbinding {
		for _, target := range env.TargetNames {
			targetMap[target]++
		}
	}
	count, err := c.Store.Count(ctx, &model.ApplicationRevision{AppPrimaryKey: app.PrimaryKey()}, &datastore.FilterOptions{})
	if err != nil {
		return nil, err
	}
	return &apisv1.ApplicationStatisticsResponse{
		EnvCount:      int64(len(envbinding)),
		TargetCount:   int64(len(targetMap)),
		RevisionCount: count,
		WorkflowCount: c.WorkflowService.CountWorkflow(ctx, app),
	}, nil
}

// specDiffers compares two Applications as ignoreSomeParams normalises them,
// their specs and the annotations that change the render, as JSON, so neither
// key order nor the spacing of stored properties counts.
func specDiffers(deployed, current *v1beta1.Application) (bool, error) {
	normal := func(app *v1beta1.Application) (interface{}, error) {
		app = app.DeepCopy()
		ignoreSomeParams(app)
		raw, err := json.Marshal(struct {
			Annotations map[string]string       `json:"annotations,omitempty"`
			Spec        v1beta1.ApplicationSpec `json:"spec"`
		}{app.Annotations, app.Spec})
		if err != nil {
			return nil, err
		}
		var out interface{}
		return out, json.Unmarshal(raw, &out)
	}
	a, err := normal(deployed)
	if err != nil {
		return false, err
	}
	b, err := normal(current)
	if err != nil {
		return false, err
	}
	return !reflect.DeepEqual(a, b), nil
}

// CompareApp compare application
func (c *applicationServiceImpl) CompareApp(ctx context.Context, appModel *model.Application, compareReq apisv1.AppCompareReq) (*apisv1.AppCompareResponse, error) {
	var base, compareTarget *v1beta1.Application
	var err error
	var envNameByRevision string

	getRunningApp := func() *v1beta1.Application {
		var envName string
		if compareReq.CompareLatestWithRunning != nil {
			envName = compareReq.CompareLatestWithRunning.Env
		}
		if compareReq.CompareRevisionWithRunning != nil {
			envName = envNameByRevision
		}
		if envName == "" {
			return nil
		}
		app, err := c.GetApplicationCRInEnv(ctx, appModel, envName)
		if err != nil {
			klog.Errorf("failed to query the application CR %s", err.Error())
			return nil
		}
		return app
	}
	switch {
	case compareReq.CompareLatestWithRunning != nil:
		base = getRunningApp()

	case compareReq.CompareRevisionWithRunning != nil || compareReq.CompareRevisionWithLatest != nil:
		var revision = ""
		if compareReq.CompareRevisionWithRunning != nil {
			revision = compareReq.CompareRevisionWithRunning.Revision
		}
		if compareReq.CompareRevisionWithLatest != nil {
			revision = compareReq.CompareRevisionWithLatest.Revision
		}
		base, envNameByRevision, err = c.getAppModelFromRevision(ctx, appModel.Name, revision)
		if err != nil {
			klog.Errorf("failed to get the appUtil model from the revision %s", err.Error())
			break
		}
	}

	switch {
	case compareReq.CompareRevisionWithRunning != nil:
		compareTarget = getRunningApp()
	case compareReq.CompareRevisionWithLatest != nil:
		compareTarget, err = c.renderOAMApplication(ctx, appModel, "", envNameByRevision, "")
		if err != nil {
			klog.Errorf("failed to build the latest application %s", err.Error())
			break
		}
	case compareReq.CompareLatestWithRunning != nil:
		compareTarget, err = c.renderOAMApplication(ctx, appModel, "", compareReq.CompareLatestWithRunning.Env, "")
		if err != nil {
			klog.Errorf("failed to build the latest application %s", err.Error())
			break
		}
	}

	var baseAppBytes, targetAppBytes []byte

	if base != nil {
		ignoreSomeParams(base)
		baseAppBytes, err = yaml.Marshal(base)
		if err != nil {
			return nil, err
		}
	}

	if compareTarget != nil {
		ignoreSomeParams(compareTarget)
		targetAppBytes, err = yaml.Marshal(compareTarget)
		if err != nil {
			return nil, err
		}
	}

	compareResponse := &apisv1.AppCompareResponse{IsDiff: true, BaseAppYAML: string(baseAppBytes), TargetAppYAML: string(targetAppBytes)}

	if base == nil || compareTarget == nil {
		return compareResponse, nil
	}

	// The Applications' specs are compared, not their rendered resources: a
	// render outside the controller has no placement, so a source keyed on where
	// a component lands would read the wrong namespace.
	differs, err := specDiffers(base, compareTarget)
	return compareOutcome(compareResponse, differs, err), nil
}

// compareOutcome is a comparison's answer: whether the two differ, or, where the
// comparison failed, why. Either way both Applications stay in it.
func compareOutcome(resp *apisv1.AppCompareResponse, differs bool, err error) *apisv1.AppCompareResponse {
	if err != nil {
		klog.Errorf("fail to compare the application: %s", err.Error())
		resp.IsDiff = false
		resp.Error = err.Error()
		return resp
	}
	resp.IsDiff = differs
	return resp
}

// ResetAppToLatestRevision reset appUtil's component to last revision
func (c *applicationServiceImpl) ResetAppToLatestRevision(ctx context.Context, appName string) (*apisv1.AppResetResponse, error) {
	targetApp, _, err := c.getAppModelFromRevision(ctx, appName, "")
	if err != nil {
		return nil, err
	}
	return c.resetApp(ctx, targetApp)
}

// DryRunAppOrRevision dry-run application or revision
func (c *applicationServiceImpl) DryRunAppOrRevision(ctx context.Context, appModel *model.Application, dryRunReq apisv1.AppDryRunReq) (*apisv1.AppDryRunResponse, error) {
	var app *v1beta1.Application
	var err error
	switch dryRunReq.DryRunType {
	case "APP":
		app, err = c.renderOAMApplication(ctx, appModel, dryRunReq.Workflow, dryRunReq.Env, "")
		if err != nil {
			return nil, err
		}
	case "REVISION":
		app, _, err = c.getAppModelFromRevision(ctx, appModel.Name, dryRunReq.Version)
		originalApp := &v1beta1.Application{}
		if err := c.KubeClient.Get(ctx, types.NamespacedName{
			Name:      app.Name,
			Namespace: app.Namespace,
		}, originalApp); err == nil {
			app.ResourceVersion = originalApp.ResourceVersion
		}
		if err != nil {
			return nil, err
		}
	default:
		return nil, bcode.ErrApplicationDryRunFailed.SetMessage("The dry run type is not supported")
	}
	args := commonutil.Args{
		Schema: commonutil.Scheme,
	}
	_ = args.SetConfig(c.KubeConfig)
	args.SetClient(c.KubeClient)
	res := &apisv1.AppDryRunResponse{}
	dryRunResult, err := dryRunApplication(ctx, args, app)
	if err != nil {
		res.Success = false
		res.Message = err.Error()
	} else {
		res.Success = true
	}
	res.YAML = dryRunResult.String()
	return res, nil
}

func genWebhookToken() string {
	source := rand.NewSource(time.Now().UnixNano()) //nolint:gosec
	rng := rand.New(source)                         //nolint:gosec
	runes := []rune("abcdefghijklmnopqrstuvwxyz0123456789")

	b := make([]rune, defaultTokenLen)
	for i := range b {
		b[i] = runes[rng.Intn(len(runes))] //nolint:gosec
	}
	return string(b)
}

func (c *applicationServiceImpl) getAppModelFromRevision(ctx context.Context, appName string, version string) (*v1beta1.Application, string, error) {
	latestRevision, err := repository.GetApplicationRevision(ctx, c.Store, appName, version)
	if err != nil {
		return nil, "", err
	}
	oldApp := &v1beta1.Application{}
	if err := yaml.Unmarshal([]byte(latestRevision.ApplyAppConfig), oldApp); err != nil {
		return nil, "", err
	}
	return oldApp, latestRevision.EnvName, nil
}

func (c *applicationServiceImpl) resetApp(ctx context.Context, targetApp *v1beta1.Application) (*apisv1.AppResetResponse, error) {
	appPrimaryKey := targetApp.Name

	originComps, err := c.Store.List(ctx, &model.ApplicationComponent{AppPrimaryKey: appPrimaryKey}, &datastore.ListOptions{})
	if err != nil {
		return nil, bcode.ErrApplicationComponentNotExist
	}

	var originCompNames []string
	for _, entity := range originComps {
		comp := entity.(*model.ApplicationComponent)
		originCompNames = append(originCompNames, comp.Name)
	}

	var targetCompNames []string
	targetComps := targetApp.Spec.Components
	for _, comp := range targetComps {
		targetCompNames = append(targetCompNames, comp.Name)
	}

	readyToUpdate, readyToDelete, readyToAdd := utils.ThreeWaySliceCompare(originCompNames, targetCompNames)

	// delete new appUtil's components
	for _, compName := range readyToDelete {
		var component = model.ApplicationComponent{
			AppPrimaryKey: appPrimaryKey,
			Name:          compName,
		}
		if err := c.Store.Delete(ctx, &component); err != nil {
			if errors.Is(err, datastore.ErrRecordNotExist) {
				continue
			}
			klog.Warningf("delete appUtil %s comp %s failure %s", appPrimaryKey, compName, err.Error())
		}
	}

	for _, comp := range targetComps {
		// add or update new appUtil's components from old appUtil
		if slices.Contains(readyToAdd, comp.Name) || slices.Contains(readyToUpdate, comp.Name) {
			compModel, err := convert.FromCRComponent(appPrimaryKey, comp)
			if err != nil {
				return &apisv1.AppResetResponse{}, bcode.ErrInvalidProperties
			}
			properties, err := model.NewJSONStruct(comp.Properties)
			if err != nil {
				return &apisv1.AppResetResponse{}, bcode.ErrInvalidProperties
			}
			compModel.Properties = properties
			if err := c.Store.Add(ctx, &compModel); err != nil {
				if errors.Is(err, datastore.ErrRecordExist) {
					err := c.Store.Put(ctx, &compModel)
					if err != nil {
						klog.Warningf("update comp %s  for appUtil %s failure %s", comp.Name, pkgUtils.Sanitize(appPrimaryKey), err.Error())
					}
					return &apisv1.AppResetResponse{IsReset: true}, err
				}
				klog.Warningf("add comp %s  for appUtil %s failure %s", comp.Name, pkgUtils.Sanitize(appPrimaryKey), err.Error())
				return &apisv1.AppResetResponse{}, err
			}
		}
	}
	return &apisv1.AppResetResponse{IsReset: true}, nil
}

func (c *applicationServiceImpl) RollbackWithRevision(ctx context.Context, application *model.Application, revisionVersion string) (*apisv1.ApplicationRollbackResponse, error) {
	revisionDetail, err := c.DetailRevision(ctx, application.Name, revisionVersion)
	if err != nil {
		return nil, err
	}
	revision := revisionDetail.ApplicationRevision
	appCR, err := c.GetApplicationCRInEnv(ctx, application, revision.EnvName)
	if err != nil {
		return nil, err
	}
	var publishVersion = utils.GenerateVersion(revision.WorkflowName)
	noRevision := false
	revisionCRName := revision.RevisionCRName
	var rollbackApplication *v1beta1.Application
	if appCR != nil {
		// The RevisionCRName is incorrect in the old version, ignore it.
		if revision.RevisionCRName == revision.Version || revision.RevisionCRName == "" {
			noRevision = true
		} else {
			// clear the revisionCR name
			revision.RevisionCRName = ""
			if err := c.Store.Put(ctx, &revision); err != nil {
				return nil, err
			}
			_, appCR, err := appUtil.RollbackApplicationWithRevision(context.WithValue(ctx, &appUtil.RevisionContextKey, utils.AsVelaUXAdmin(ctx)), c.KubeClient, appCR.Name, appCR.Namespace, revision.RevisionCRName, publishVersion)
			if err != nil {
				switch {
				case errors.Is(err, appUtil.ErrNotMatchRevision):
					noRevision = true
				case errors.Is(err, appUtil.ErrRevisionNotChange):
					return nil, bcode.ErrApplicationRevisionConflict
				default:
					revision.RevisionCRName = revisionCRName
					if err := c.Store.Put(ctx, &revision); err != nil {
						return nil, err
					}
					return nil, err
				}
			}
			rollbackApplication = appCR
		}
	}

	// Rollback by the local revision
	if appCR == nil || noRevision {
		rollBackApp := &v1beta1.Application{}
		if err := yaml.Unmarshal([]byte(revision.ApplyAppConfig), rollBackApp); err != nil {
			return nil, err
		}
		oam.SetPublishVersion(rollBackApp, publishVersion)
		if appCR != nil {
			rollBackApp.ResourceVersion = appCR.ResourceVersion
			keepLiveReconciliation(rollBackApp, appCR)
		} else {
			rollBackApp.ResourceVersion = ""
		}
		err = c.Apply.Apply(ctx, rollBackApp)
		if err != nil {
			klog.Errorf("rollback the appUtil %s failure %s", application.PrimaryKey(), err.Error())
			return nil, err
		}
		rollbackApplication = rollBackApp
	}

	work, _, err := convert.FromCRWorkflow(ctx, c.KubeClient, application.PrimaryKey(), rollbackApplication, revision.EnvName)
	if err != nil {
		return nil, err
	}
	// The deploy version is the primary key of the revision
	if rollbackApplication.Annotations[oam.AnnotationDeployVersion] == "" {
		rollbackApplication.Annotations[oam.AnnotationDeployVersion] = publishVersion
	}
	record, err := c.WorkflowService.CreateWorkflowRecord(ctx, application, rollbackApplication, &work)
	if err != nil {
		return nil, fmt.Errorf("create workflow record failure %w", err)
	}
	return &apisv1.ApplicationRollbackResponse{
		WorkflowRecord: assembler.ConvertFromRecordModel(record).WorkflowRecordBase,
	}, nil
}

func dryRunApplication(ctx context.Context, c commonutil.Args, app *v1beta1.Application) (bytes.Buffer, error) {
	var buff = bytes.Buffer{}
	if _, err := fmt.Fprintf(&buff, "---\n# Application(%s) \n---\n\n", app.Name); err != nil {
		return buff, fmt.Errorf("fail to write to buff %w", err)
	}
	result, err := yaml.Marshal(app)
	if err != nil {
		return buff, fmt.Errorf("marshal appUtil: %w", err)
	}
	buff.Write(result)

	newClient, err := c.GetClient()
	if err != nil {
		return buff, err
	}
	var objects []*unstructured.Unstructured
	if err != nil {
		return buff, err
	}
	config, err := c.GetConfig()
	if err != nil {
		return buff, err
	}
	dryRunOpt := dryrun.NewDryRunOption(newClient, config, objects, true)
	dryRunOpt.GenerateAppFile = func(ctx context.Context, app *v1beta1.Application) (*appfile.Appfile, error) {
		generateCtx := utils.AsVelaUXAdmin(ctx)
		return dryRunOpt.Parser.GenerateAppFileFromApp(generateCtx, app)
	}
	comps, policies, err := dryRunOpt.ExecuteDryRun(ctx, app)
	if err != nil {
		return buff, err
	}
	if err = dryRunOpt.PrintDryRun(&buff, app.Name, comps, policies); err != nil {
		return buff, err
	}
	return buff, nil
}

// ignoreSomeParams ignore some parameters before comparing the appUtil changes.
// ignore the workflow spec
// renderAnnotations are the Application annotations that change how KubeVela
// renders it, which a comparison keeps.
var renderAnnotations = []string{
	oam.AnnotationCelExpressions,
	oam.AnnotationAutoUpdate,
	oam.AnnotationFilterAnnotationKeys,
	oam.AnnotationFilterLabelKeys,
}

// ignoreSomeParams reduces an Application to what decides its render: its name,
// namespace, spec and renderAnnotations, with components and policies sorted.
func ignoreSomeParams(o *v1beta1.Application) {
	var defaultApplication = v1beta1.Application{}
	defaultApplication.Spec = o.Spec
	defaultApplication.Name = o.Name
	defaultApplication.Namespace = o.Namespace
	for _, key := range renderAnnotations {
		if v, ok := o.Annotations[key]; ok {
			if defaultApplication.Annotations == nil {
				defaultApplication.Annotations = map[string]string{}
			}
			defaultApplication.Annotations[key] = v
		}
	}

	sort.Slice(defaultApplication.Spec.Policies, func(i, j int) bool {
		return defaultApplication.Spec.Policies[i].Name < defaultApplication.Spec.Policies[j].Name
	})
	sort.Slice(defaultApplication.Spec.Components, func(i, j int) bool {
		return defaultApplication.Spec.Components[i].Name < defaultApplication.Spec.Components[j].Name
	})
	*o = defaultApplication
}

// NewTestApplicationService create the application service instance for testing
func NewTestApplicationService(ds datastore.DataStore, c client.Client, cfg *rest.Config) ApplicationService {
	targetImpl := &targetServiceImpl{K8sClient: c, Store: ds}
	envImpl := &envServiceImpl{KubeClient: c, Store: ds}
	rbacService := &rbacServiceImpl{Store: ds}
	userService := &userServiceImpl{Store: ds, RbacService: rbacService, SysService: systemInfoServiceImpl{Store: ds}}
	projectService := &projectServiceImpl{
		K8sClient:     c,
		Store:         ds,
		RbacService:   rbacService,
		TargetService: targetImpl,
		UserService:   userService,
		EnvService:    envImpl,
	}
	userService.ProjectService = projectService
	envImpl.ProjectService = projectService
	workflowService := &workflowServiceImpl{
		Store:      ds,
		KubeClient: c,
		Apply:      apply.NewAPIApplicator(c),
		EnvService: envImpl,
	}
	def := &definitionServiceImpl{KubeClient: c}
	envbinding := &envBindingServiceImpl{
		Store:             ds,
		WorkflowService:   workflowService,
		EnvService:        envImpl,
		DefinitionService: def,
		KubeClient:        c,
	}
	workflowService.EnvBindingService = envbinding
	return &applicationServiceImpl{
		Store:            ds,
		KubeClient:       c,
		ServerKubeClient: c,
		KubeConfig:       cfg,
		Apply:            apply.NewAPIApplicator(c),
		WorkflowService: &workflowServiceImpl{
			Store:             ds,
			KubeClient:        c,
			Apply:             apply.NewAPIApplicator(c),
			EnvService:        envImpl,
			EnvBindingService: envbinding,
		},
		EnvService:        envImpl,
		EnvBindingService: envbinding,
		TargetService:     targetImpl,
		DefinitionService: def,
		ProjectService:    projectService,
		UserService:       userService,
	}
}

// handlePolicyBindingWorkflowStep handle every operation(create/update) against policy, if this policy is bind to a workflow step, will recorde in workflow step.
func (c *applicationServiceImpl) handlePolicyBindingWorkflowStep(ctx context.Context, app *model.Application, policyName string, wfBindings []apisv1.WorkflowPolicyBinding) error {
	const pattern string = "%s-%s"
	bindings := map[string]bool{}
	for _, binding := range wfBindings {
		for _, s := range binding.Steps {
			bindings[fmt.Sprintf(pattern, binding.Name, s)] = true
		}
	}

	workflows, err := c.WorkflowService.ListApplicationWorkflow(ctx, app)
	if err != nil {
		return err
	}
	needUpdate := false
	for _, w := range workflows {
		for i, step := range w.Steps {
			p := step.Properties
			policies, properties, err := extractPolicyListAndProperty(p)
			if err != nil {
				return err
			}
			if policies == nil || properties == nil {
				policies = []string{}
				properties = map[string]interface{}{}
			}
			var added, deleted bool
			if ok := bindings[fmt.Sprintf(pattern, w.Name, step.Name)]; ok {
				policies, added = guaranteePolicyExist(policies, policyName)
			} else {
				policies, deleted = guaranteePolicyNotExist(policies, policyName)
			}
			if added || deleted {
				properties["policies"] = policies
				w.Steps[i].Properties = properties
				needUpdate = true
			}
		}
		if needUpdate {
			_, err := c.WorkflowService.UpdateWorkflow(ctx,
				&model.Workflow{
					BaseModel:     model.BaseModel{CreateTime: w.CreateTime, UpdateTime: time.Now()},
					Description:   w.Description,
					Name:          w.Name,
					Alias:         w.Alias,
					Default:       &w.Default,
					AppPrimaryKey: app.Name,
					EnvName:       w.EnvName,
				}, apisv1.UpdateWorkflowRequest{Steps: w.Steps, Description: w.Description})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// checkPolicyUsedByWorkflow check a policy whether used by any workflow step
func (c *applicationServiceImpl) checkPolicyUsedByWorkflow(ctx context.Context, app *model.Application, policyName string) (bool, error) {
	wlb, err := c.findAllBindingPolicyWorkflowStep(ctx, app, policyName)
	if err != nil {
		return false, err
	}
	return len(wlb) != 0, nil
}

func (c *applicationServiceImpl) findAllBindingPolicyWorkflowStep(ctx context.Context, app *model.Application, policyName string) ([]apisv1.WorkflowPolicyBinding, error) {
	var res []apisv1.WorkflowPolicyBinding
	workflows, err := c.WorkflowService.ListApplicationWorkflow(ctx, app)
	if err != nil {
		return nil, err
	}
	for _, w := range workflows {
		var wlb apisv1.WorkflowPolicyBinding
		have := false
		for _, step := range w.Steps {
			p := step.Properties
			policies, _, err := extractPolicyListAndProperty(p)
			if err != nil {
				return nil, err
			}
			for _, policy := range policies {
				if policy == policyName {
					wlb.Steps = append(wlb.Steps, step.Name)
					have = true
				}
			}
		}
		if have {
			wlb.Name = w.Name
			res = append(res, wlb)
		}
	}
	return res, nil
}

// matchesQuery reports whether an app's name, alias or description contains query, ignoring
// case; an empty query matches every app.
func matchesQuery(app *model.Application, query string) bool {
	if query == "" {
		return true
	}
	query = strings.ToLower(query)
	for _, field := range []string{app.Name, app.Alias, app.Description} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

// definitionName is the definition object a type names, without the version it
// may be pinned to: webapp@v1.1.0 is a webapp, and a crate's
// kserve/v1alpha1/inference-service is kserve-v1alpha1-inference-service.
func definitionName(typeName string) string {
	if t, ok := utils.ParseDefinitionType(typeName); ok {
		return t.Object
	}
	name, _, _ := strings.Cut(typeName, "@")
	return name
}
