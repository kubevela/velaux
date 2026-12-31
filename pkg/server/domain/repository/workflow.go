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

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kubevela/velaux/pkg/server/utils"

	wfTypesv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1alpha1"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/oam/util"
	pkgUtils "github.com/oam-dev/kubevela/pkg/utils"
	"github.com/oam-dev/kubevela/pkg/workflow/step"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/event/sync/convert"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

type state int

const (
	// keepState means this step or policy does not need to change
	keepState state = iota
	// newState means this step or policy needs to add
	newState
	// updateState means this step or policy needs to update with new
	updateState
	// deleteState means this step or policy needs to delete
	deleteState
	// modifyState means this step need to change the policies
	modifyState
)

const (
	// Deploy2Env deploy app to target cluster, suitable for common applications
	Deploy2Env string = "deploy2env"
	// DeployCloudResource deploy app to local and copy secret to target cluster, suitable for cloud application.
	DeployCloudResource string = "deploy-cloud-resource"
	// TerraformWorkloadType cloud application
	TerraformWorkloadType string = "configurations.terraform.core.oam.dev"
	// TerraformWorkloadKind terraform workload kind
	TerraformWorkloadKind string = "Configuration"
)

type workflowStep struct {
	name     string
	stepType string
	policies []*policy
	state    state
}

type policy struct {
	name       string
	policyType string
	targets    []string
	state      state
}

type steps []*workflowStep

func (s steps) getSteps(new, exist []model.WorkflowStep) []model.WorkflowStep {
	var existMaps = make(map[string]model.WorkflowStep, len(exist))
	var newMaps = make(map[string]model.WorkflowStep, len(new))
	for i, s := range exist {
		existMaps[s.Name] = exist[i]
	}
	for i, s := range new {
		newMaps[s.Name] = new[i]
	}
	var result []model.WorkflowStep
	for _, step := range s {
		switch step.state {
		case keepState:
			result = append(result, existMaps[step.name])
		case updateState, newState:
			result = append(result, newMaps[step.name])
		case modifyState:
			if step.stepType == "deploy" {
				modelStep := existMaps[step.name]
				var policies []string
				for _, p := range step.policies {
					if p.state != deleteState {
						policies = append(policies, p.name)
					}
				}
				(*modelStep.Properties)["policies"] = policies
				result = append(result, modelStep)
			}
		default:
		}
	}
	return result
}

// getPolicies return the created, updated and deleted policies
func (s steps) getPolicies(existPolicies, policies []datastore.Entity) (c, u, d []datastore.Entity) {
	var created, updated, deleted []datastore.Entity
	var tagDeleted = make(map[string]string)
	var tagCreated = make(map[string]string)
	var tagUpdated = make(map[string]string)
	var tagKept = make(map[string]string)
	for _, step := range s {
		for _, p := range step.policies {
			switch p.state {
			case deleteState:
				// maybe the multiple target use the one policy, so if the policy is keep, can not delete it
				if p.policyType == v1alpha1.EnvBindingPolicyType && tagKept[p.name] != "" {
					continue
				}
				tagDeleted[p.name] = p.name
			case newState:
				tagCreated[p.name] = p.name
			case updateState:
				tagUpdated[p.name] = p.name
			default:
				tagKept[p.name] = p.name
				// maybe the multiple target use the one policy, so if the policy is keep, can not delete it
				if _, ok := tagDeleted[p.name]; ok && p.policyType == v1alpha1.EnvBindingPolicyType {
					delete(tagDeleted, p.name)
				}
			}
		}
	}
	for i, p := range existPolicies {
		policy := p.(*model.ApplicationPolicy)
		if _, ok := tagDeleted[policy.Name]; ok {
			deleted = append(deleted, existPolicies[i])
			delete(tagDeleted, policy.Name)
		}
	}
	for i, p := range policies {
		policy := p.(*model.ApplicationPolicy)
		// if the policy in updated and created, only set to updated
		if _, ok := tagUpdated[policy.Name]; ok {
			updated = append(updated, policies[i])
			delete(tagUpdated, policy.Name)
			delete(tagCreated, policy.Name)
			continue
		}
		if _, ok := tagCreated[policy.Name]; ok {
			created = append(created, policies[i])
			delete(tagCreated, policy.Name)
		}
	}
	return created, updated, deleted
}

func (s steps) String() string {
	strBuffer := strings.Builder{}
	for _, step := range s {
		fmt.Fprintf(&strBuffer, "step: %s/%s state: %v \n", step.name, step.stepType, step.state)
		for _, p := range step.policies {
			fmt.Fprintf(&strBuffer, "\t policy: %s/%s state: %v targets: %v\n", p.name, p.policyType, p.state, p.targets)
		}
	}
	return strBuffer.String()
}

func createWorkflowSteps(steps []model.WorkflowStep, policies []datastore.Entity) steps {
	var policyMap = make(map[string]*policy)
	var workflowSteps []*workflowStep
	for _, entity := range policies {
		p := entity.(*model.ApplicationPolicy)
		switch p.Type {
		case v1alpha1.TopologyPolicyType:
			var targets []string
			var topology v1alpha1.TopologyPolicySpec
			if err := json.Unmarshal([]byte(p.Properties.JSON()), &topology); err != nil {
				continue
			}
			for _, clu := range topology.Clusters {
				targets = append(targets, fmt.Sprintf("%s/%s", clu, topology.Namespace))
			}
			policyMap[p.Name] = &policy{
				name:       p.Name,
				policyType: p.Type,
				targets:    targets,
			}
		case v1alpha1.EnvBindingPolicyType:
			var envBinding v1alpha1.EnvBindingSpec
			if err := json.Unmarshal([]byte(p.Properties.JSON()), &envBinding); err != nil {
				continue
			}
			for _, env := range envBinding.Envs {
				targets := []string{fmt.Sprintf("%s/%s", env.Placement.ClusterSelector.Name, env.Placement.NamespaceSelector.Name)}
				policyMap[p.Name+"-"+env.Name] = &policy{
					name:       p.Name,
					policyType: p.Type,
					targets:    targets,
				}
			}

		}
	}
	for _, wStep := range steps {
		switch wStep.Type {
		case step.DeployWorkflowStep:
			var deploySpec step.DeployWorkflowStepSpec
			if err := json.Unmarshal([]byte(wStep.Properties.JSON()), &deploySpec); err != nil {
				continue
			}
			var policies []*policy
			for _, policyName := range deploySpec.Policies {
				if _, ok := policyMap[policyName]; ok {
					policies = append(policies, policyMap[policyName])
				}
			}
			workflowSteps = append(workflowSteps, &workflowStep{
				name:     wStep.Name,
				stepType: wStep.Type,
				policies: policies,
			})
		case Deploy2Env, DeployCloudResource:
			var deploySpec = make(map[string]interface{})
			if err := json.Unmarshal([]byte(wStep.Properties.JSON()), &deploySpec); err != nil {
				continue
			}
			policyName, _ := deploySpec["policy"].(string)
			envName, _ := deploySpec["env"].(string)
			if policyName != "" {
				if p, ok := policyMap[policyName+"-"+envName]; ok {
					workflowSteps = append(workflowSteps, &workflowStep{
						name:     wStep.Name,
						stepType: wStep.Type,
						policies: []*policy{p},
					})
				}
			}
		default:
			workflowSteps = append(workflowSteps, &workflowStep{
				name:     wStep.Name,
				stepType: wStep.Type,
				state:    keepState,
			})
		}
	}
	return workflowSteps
}

// compareWorkflowSteps compare the old workflow steps with new workflow steps
// will set the workflow step and policy state
func compareWorkflowSteps(old, new steps) steps {
	var oldTargets, newTargets []string
	cacheTarget := func(t string, targets []string) []string {
		if t == DeployCloudResource {
			var re []string
			for _, t := range targets {
				re = append(re, "c-"+t)
			}
			return re
		}
		return targets
	}
	for _, step := range old {
		for _, p := range step.policies {
			oldTargets = append(oldTargets, cacheTarget(step.stepType, p.targets)...)
		}
	}
	for _, step := range new {
		for _, p := range step.policies {
			newTargets = append(newTargets, cacheTarget(step.stepType, p.targets)...)
		}
	}

	_, needDeleted, needAdded := utils.ThreeWaySliceCompare(oldTargets, newTargets)
	var workflowSteps []*workflowStep

	var deployCloudResourcePolicyExist = false
	for j := range old {
		oldStep := old[j]
		var deletedPolicyCount = 0
		for i := range oldStep.policies {
			p := oldStep.policies[i]
			if utils.SliceIncludeSlice(needDeleted, cacheTarget(oldStep.stepType, p.targets)) {
				p.state = deleteState
				deletedPolicyCount++
			}
		}
		if deletedPolicyCount != 0 && deletedPolicyCount == len(oldStep.policies) {
			oldStep.state = deleteState
		} else if deletedPolicyCount != 0 {
			oldStep.state = modifyState
		}
		workflowSteps = append(workflowSteps, oldStep)
		if oldStep.stepType == DeployCloudResource {
			deployCloudResourcePolicyExist = true
		}
	}
	for j := range new {
		newStep := new[j]
		for i := range newStep.policies {
			p := newStep.policies[i]
			if utils.SliceIncludeSlice(needAdded, cacheTarget(newStep.stepType, p.targets)) {
				if p.policyType == v1alpha1.EnvBindingPolicyType && deployCloudResourcePolicyExist {
					p.state = updateState
				} else {
					p.state = newState
				}
				newStep.state = newState
				if newStep.stepType == DeployCloudResource {
					workflowSteps = append([]*workflowStep{newStep}, workflowSteps...)
				} else {
					workflowSteps = append(workflowSteps, newStep)
				}
			}
		}
	}
	return workflowSteps
}

// missingTargets lists the names an env holds that the target lookup didn't return.
func missingTargets(names []string, found []datastore.Entity) []string {
	have := make(map[string]bool, len(found))
	for _, e := range found {
		have[e.(*model.Target).Name] = true
	}
	var missing []string
	for _, n := range names {
		if !have[n] {
			missing = append(missing, n)
		}
	}
	return missing
}

// UpdateEnvWorkflow will update env workflow internally
func UpdateEnvWorkflow(ctx context.Context, kubeClient client.Client, ds datastore.DataStore, app *model.Application, env *model.Env) error {
	workflow, existPolicies, err := envWorkflowAndPolicies(ctx, ds, app, env)
	if err != nil || workflow == nil {
		return err
	}
	return updateEnvWorkflow(ctx, kubeClient, ds, app, env, workflow, existPolicies)
}

// envWorkflowAndPolicies are the app's workflow for env, nil if it has none, and its placement policies.
func envWorkflowAndPolicies(ctx context.Context, ds datastore.DataStore, app *model.Application, env *model.Env) (*model.Workflow, []datastore.Entity, error) {
	workflow, err := GetWorkflowForApp(ctx, ds, app, ConvertWorkflowName(env.Name))
	if err != nil {
		if errors.Is(err, bcode.ErrWorkflowNotExist) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	existPolicies, err := ds.List(ctx, &model.ApplicationPolicy{AppPrimaryKey: app.PrimaryKey()}, &datastore.ListOptions{
		FilterOptions: datastore.FilterOptions{
			In: []datastore.InQueryOption{{
				Key:    "type",
				Values: []string{v1alpha1.TopologyPolicyType, v1alpha1.EnvBindingPolicyType},
			}},
		},
	})
	if err != nil {
		return nil, nil, err
	}
	return workflow, existPolicies, nil
}

// SyncEnvPlacement brings the app's workflow for env in line with the env's targets, which were previous: steps and
// policies are added for the targets it gained and removed for those it lost. A target the workflow no longer deploys
// to stays out, as a step a user removed. An env left with no targets keeps its workflow, which Deploy then refuses.
func SyncEnvPlacement(ctx context.Context, kubeClient client.Client, ds datastore.DataStore, app *model.Application, env *model.Env, previous []string) error {
	if app.FromCluster() || len(env.Targets) == 0 {
		return nil
	}
	_, removed, added := utils.ThreeWaySliceCompare(previous, env.Targets)
	if len(removed) == 0 && len(added) == 0 {
		return nil
	}
	workflow, existPolicies, err := envWorkflowAndPolicies(ctx, ds, app, env)
	if err != nil || workflow == nil {
		return err
	}
	deployed := map[string]bool{}
	for _, s := range workflow.Steps {
		deployed[strings.TrimSuffix(s.Name, "-cloud-resource")] = true
	}
	wanted := *env
	wanted.Targets = nil
	for _, t := range env.Targets {
		if deployed[t] || slices.Contains(added, t) {
			wanted.Targets = append(wanted.Targets, t)
		}
	}
	return updateEnvWorkflow(ctx, kubeClient, ds, app, &wanted, workflow, existPolicies)
}

// SyncEnvPlacements runs SyncEnvPlacement for every app bound to env, carrying on past one that fails. A binding whose
// app is gone is skipped.
func SyncEnvPlacements(ctx context.Context, kubeClient client.Client, ds datastore.DataStore, env *model.Env, previous []string) error {
	bindings, err := ds.List(ctx, &model.EnvBinding{Name: env.Name}, nil)
	if err != nil {
		return err
	}
	var errs []error
	for _, b := range bindings {
		app := &model.Application{Name: b.(*model.EnvBinding).AppPrimaryKey}
		if err := ds.Get(ctx, app); err != nil {
			if !errors.Is(err, datastore.ErrRecordNotExist) {
				errs = append(errs, fmt.Errorf("app %s: %w", app.Name, err))
			}
			continue
		}
		if err := SyncEnvPlacement(ctx, kubeClient, ds, app, env, previous); err != nil {
			errs = append(errs, fmt.Errorf("app %s: %w", app.Name, err))
		}
	}
	return errors.Join(errs...)
}

// updateEnvWorkflow keeps the workflow's own steps and brings its delivery target steps in line with env's targets.
func updateEnvWorkflow(ctx context.Context, kubeClient client.Client, ds datastore.DataStore, app *model.Application, env *model.Env, workflow *model.Workflow, existPolicies []datastore.Entity) error {
	envSteps, policies, err := GenEnvWorkflowStepsAndPolicies(ctx, kubeClient, ds, env, app)
	if err != nil {
		return err
	}

	workflowSteps := compareWorkflowSteps(createWorkflowSteps(workflow.Steps, existPolicies), createWorkflowSteps(envSteps, policies))

	// update the workflow
	if err := UpdateWorkflowSteps(ctx, ds, workflow, workflowSteps.getSteps(envSteps, workflow.Steps)); err != nil {
		return fmt.Errorf("fail to update the workflow steps %w", err)
	}

	// update the policies
	created, updated, deleted := workflowSteps.getPolicies(existPolicies, policies)
	for _, d := range deleted {
		if err := ds.Delete(ctx, d); err != nil {
			klog.Errorf("fail to delete the policy %s", err.Error())
		}
		klog.Infof("deleted a policy %s where update the workflow", d.PrimaryKey())
	}

	if err := ds.BatchAdd(ctx, created); err != nil {
		klog.Errorf("fail to create the policy %s", err.Error())
	}

	for _, d := range updated {
		if err := ds.Put(ctx, d); err != nil {
			klog.Errorf("fail to update the policy %s", err.Error())
		}
		klog.Infof("updated a policy %s where update the workflow", d.PrimaryKey())
	}

	return nil
}

// UpdateAppEnvWorkflow will update the all env workflows internally of the specified app, unless it came from the cluster
func UpdateAppEnvWorkflow(ctx context.Context, kubeClient client.Client, ds datastore.DataStore, app *model.Application) error {
	// An app from the cluster deploys where its own workflow and policies say, so they aren't regenerated from env targets.
	if app.FromCluster() {
		return nil
	}
	envbindings, err := ListEnvBindings(ctx, ds, EnvListOption{AppPrimaryKey: app.PrimaryKey(), ProjectName: app.Project})
	if err != nil {
		return err
	}
	var envNames []string
	for _, binding := range envbindings {
		envNames = append(envNames, binding.Name)
	}
	if len(envNames) == 0 {
		return nil
	}
	envs, err := ListEnvs(ctx, ds, &datastore.ListOptions{
		FilterOptions: datastore.FilterOptions{
			In: []datastore.InQueryOption{
				{
					Key:    "name",
					Values: envNames,
				},
			},
		},
	})
	if err != nil {
		return err
	}
	for i := range envs {
		if err := UpdateEnvWorkflow(ctx, kubeClient, ds, app, envs[i]); err != nil {
			klog.Errorf("fail to update the env workflow %s", envs[i].PrimaryKey())
		}
	}
	klog.Infof("The env workflows of app %s updated successfully", pkgUtils.Sanitize(app.PrimaryKey()))
	return nil
}

// GetComponentDefinition reads the system ComponentDefinition a component type names.
func GetComponentDefinition(ctx context.Context, kubeClient client.Client, typeName string) (*v1beta1.ComponentDefinition, error) {
	var componentDefinition v1beta1.ComponentDefinition
	name := typeName
	if t, ok := utils.ParseDefinitionType(typeName); ok {
		name = t.Object
	}
	if err := kubeClient.Get(ctx, k8stypes.NamespacedName{Namespace: types.DefaultKubeVelaNS, Name: name}, &componentDefinition); err != nil {
		return nil, err
	}
	return &componentDefinition, nil
}

// HaveTerraformWorkload there is at least one component with terraform workload
func HaveTerraformWorkload(ctx context.Context, kubeClient client.Client, components []datastore.Entity) (terraformComponents []*model.ApplicationComponent) {
	getComponentDeployType := func(component *model.ApplicationComponent) string {
		definition, err := GetComponentDefinition(ctx, kubeClient, component.Type)
		if err != nil {
			klog.Errorf("get component definition %s failure %s", component.Type, err.Error())
			// using Deploy2Env by default
		}
		if definition != nil {
			if definition.Spec.Workload.Type == TerraformWorkloadType {
				return DeployCloudResource
			}
			if definition.Spec.Workload.Definition.Kind == TerraformWorkloadKind {
				return DeployCloudResource
			}
		}
		return step.DeployWorkflowStep
	}
	for _, component := range components {
		if getComponentDeployType(component.(*model.ApplicationComponent)) == DeployCloudResource {
			terraformComponents = append(terraformComponents, component.(*model.ApplicationComponent))
		}
	}
	return terraformComponents
}

func createOverrideConfigForTerraformComponent(env *model.Env, target *model.Target, terraformComponents []*model.ApplicationComponent) v1alpha1.EnvConfig {
	placement := v1alpha1.EnvPlacement{}
	if target.Cluster != nil {
		placement.ClusterSelector = &common.ClusterSelector{Name: target.Cluster.ClusterName}
		placement.NamespaceSelector = &v1alpha1.NamespaceSelector{Name: target.Cluster.Namespace}
	}
	var componentPatches []v1alpha1.EnvComponentPatch
	// init cloud application region and provider info
	for _, component := range terraformComponents {
		properties := model.JSONStruct{
			"providerRef": map[string]interface{}{
				"name": "default",
			},
			"writeConnectionSecretToRef": map[string]interface{}{
				"name":      fmt.Sprintf("%s-%s", component.Name, env.Name),
				"namespace": env.Namespace,
			},
		}
		if region, ok := target.Variable["region"]; ok {
			properties["customRegion"] = region
		}
		if providerName, ok := target.Variable["providerName"]; ok {
			properties["providerRef"].(map[string]interface{})["name"] = providerName
		}
		if providerNamespace, ok := target.Variable["providerNamespace"]; ok {
			properties["providerRef"].(map[string]interface{})["namespace"] = providerNamespace
		}
		componentPatches = append(componentPatches, v1alpha1.EnvComponentPatch{
			Name:       component.Name,
			Properties: properties.RawExtension(),
			Type:       component.Type,
		})
	}

	return v1alpha1.EnvConfig{
		Name:      genPolicyEnvName(target.Name),
		Placement: placement,
		Patch: v1alpha1.EnvPatch{
			Components: componentPatches,
		},
	}
}

// GenEnvWorkflowStepsAndPolicies will generate workflow steps and policies for an env and application
func GenEnvWorkflowStepsAndPolicies(ctx context.Context, kubeClient client.Client, ds datastore.DataStore, env *model.Env, app *model.Application) ([]model.WorkflowStep, []datastore.Entity, error) {
	var workflowSteps []wfTypesv1alpha1.WorkflowStep
	var policies []datastore.Entity
	components, err := ds.List(ctx, &model.ApplicationComponent{AppPrimaryKey: app.PrimaryKey()}, nil)
	if err != nil {
		klog.Errorf("list application component list failure %s", err.Error())
	}
	userName, _ := ctx.Value(&apisv1.CtxKeyUser).(string)
	terraformComponents := HaveTerraformWorkload(ctx, kubeClient, components)

	var targets []datastore.Entity
	if len(env.Targets) > 0 {
		targets, err = ds.List(ctx, &model.Target{Project: env.Project}, &datastore.ListOptions{FilterOptions: datastore.FilterOptions{
			In: []datastore.InQueryOption{{
				Key:    "name",
				Values: env.Targets,
			}},
		}})
		if err != nil {
			return nil, nil, fmt.Errorf("fail to list the targets of env %s: %w", env.Name, err)
		}
	}
	if missing := missingTargets(env.Targets, targets); len(missing) > 0 {
		return nil, nil, fmt.Errorf("env %s lists targets %s, which don't exist in project %s: %w", env.Name, strings.Join(missing, ", "), env.Project, bcode.ErrTargetNotExist)
	}
	if len(terraformComponents) > 0 {
		appPolicy := &model.ApplicationPolicy{
			AppPrimaryKey: app.PrimaryKey(),
			Name:          genPolicyName(env.Name),
			Description:   "auto generated",
			Type:          v1alpha1.EnvBindingPolicyType,
			Creator:       userName,
			EnvName:       env.Name,
		}
		var envs []v1alpha1.EnvConfig
		// gen workflow step and policies for all targets
		for i := range targets {
			target := targets[i].(*model.Target)
			step := wfTypesv1alpha1.WorkflowStep{
				WorkflowStepBase: wfTypesv1alpha1.WorkflowStepBase{
					Name: target.Name + "-cloud-resource",
					Type: DeployCloudResource,
					Properties: util.Object2RawExtension(map[string]string{
						"policy": genPolicyName(env.Name),
						"env":    genPolicyEnvName(target.Name),
					}),
				},
			}
			workflowSteps = append(workflowSteps, step)
			envs = append(envs, createOverrideConfigForTerraformComponent(env, target, terraformComponents))
		}
		properties, err := model.NewJSONStructByStruct(v1alpha1.EnvBindingSpec{
			Envs: envs,
		})
		if err != nil {
			klog.Errorf("fail to create the properties of the topology policy, %s", err.Error())
		} else {
			appPolicy.Properties = properties
			policies = append(policies, appPolicy)
		}
	}
	if len(components) > len(terraformComponents) || len(components) == 0 {
		// gen workflow step and policies for all targets
		for i := range targets {
			target := targets[i].(*model.Target)
			if target.Cluster == nil {
				continue
			}
			step := wfTypesv1alpha1.WorkflowStep{
				WorkflowStepBase: wfTypesv1alpha1.WorkflowStepBase{
					Name: target.Name,
					Type: step.DeployWorkflowStep,
					Properties: util.Object2RawExtension(map[string]interface{}{
						"policies": []string{target.Name},
					}),
				},
			}
			workflowSteps = append(workflowSteps, step)
			appPolicy := &model.ApplicationPolicy{
				AppPrimaryKey: app.PrimaryKey(),
				Name:          target.Name,
				Description:   fmt.Sprintf("auto generated by the target %s", target.Name),
				Type:          v1alpha1.TopologyPolicyType,
				Creator:       userName,
				EnvName:       env.Name,
			}
			properties, err := model.NewJSONStructByStruct(v1alpha1.TopologyPolicySpec{
				Placement: v1alpha1.Placement{
					Clusters: []string{target.Cluster.ClusterName},
				},
				Namespace: target.Cluster.Namespace,
			})
			if err != nil {
				klog.Errorf("fail to create the properties of the topology policy, %s", err.Error())
				continue
			}
			appPolicy.Properties = properties
			policies = append(policies, appPolicy)
		}
	}
	var steps []model.WorkflowStep
	for _, step := range workflowSteps {
		base, err := convert.FromCRWorkflowStepBase(step.WorkflowStepBase)
		if err != nil {
			klog.Errorf("workflow %s step %s properties is invalid %s", pkgUtils.Sanitize(app.Name), pkgUtils.Sanitize(step.Name), err.Error())
			continue
		}
		base.Alias, base.Description = deployStepLabels(step.Name)
		ws := model.WorkflowStep{
			WorkflowStepBase: *base,
			SubSteps:         make([]model.WorkflowStepBase, 0),
		}
		// no sub steps handle here
		steps = append(steps, ws)
	}
	return steps, policies, nil
}

// UpdateWorkflowSteps will update workflow with new steps
// deployStepLabels are the alias and description of a generated step deploying
// to a target; a cloud-resource step is labelled after the target it serves.
func deployStepLabels(stepName string) (alias, description string) {
	targetName := strings.Replace(stepName, "-cloud-resource", "", 1)
	return fmt.Sprintf("Deploy to %s", targetName), fmt.Sprintf("deploy app to delivery target %s", targetName)
}

func UpdateWorkflowSteps(ctx context.Context, ds datastore.DataStore, workflow *model.Workflow, steps []model.WorkflowStep) error {
	workflow.Steps = steps
	return ds.Put(ctx, workflow)
}

// GetWorkflowForApp get the specified workflow of the application
func GetWorkflowForApp(ctx context.Context, ds datastore.DataStore, app *model.Application, workflowName string) (*model.Workflow, error) {
	var workflow = model.Workflow{
		Name:          workflowName,
		AppPrimaryKey: app.PrimaryKey(),
	}
	if err := ds.Get(ctx, &workflow); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrWorkflowNotExist
		}
		return nil, err
	}
	return &workflow, nil
}

// GetWorkflowByEnv get the workflow by specified environment name.
func GetWorkflowByEnv(ctx context.Context, ds datastore.DataStore, app *model.Application, envName string) (*model.Workflow, error) {
	var workflow = model.Workflow{
		AppPrimaryKey: app.PrimaryKey(),
		EnvName:       envName,
	}
	res, err := ds.List(ctx, &workflow, nil)
	if err != nil {
		return nil, err
	}
	if len(res) > 0 {
		return res[0].(*model.Workflow), nil
	}
	return nil, bcode.ErrWorkflowNotExist
}

// ListWorkflowForApp list all workflows of the application
func ListWorkflowForApp(ctx context.Context, ds datastore.DataStore, appPrimaryKey string) ([]*model.Workflow, error) {
	var workflow = model.Workflow{
		AppPrimaryKey: appPrimaryKey,
	}
	workflows, err := ds.List(ctx, &workflow, &datastore.ListOptions{SortBy: []datastore.SortOption{{Key: "createTime", Order: datastore.SortOrderDescending}}})
	if err != nil {
		return nil, err
	}
	var res []*model.Workflow
	for _, w := range workflows {
		res = append(res, w.(*model.Workflow))
	}
	return res, nil
}

// ConvertWorkflowName generate the workflow name
func ConvertWorkflowName(envName string) string {
	return fmt.Sprintf("workflow-%s", envName)
}

func genPolicyName(envName string) string {
	return fmt.Sprintf("%s-%s", EnvBindingPolicyDefaultName, envName)
}

func genPolicyEnvName(targetName string) string {
	return targetName
}
