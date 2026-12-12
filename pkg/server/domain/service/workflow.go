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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"cuelang.org/go/cue"

	"github.com/spf13/cast"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	wfTypesv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
	workflowv1alpha1 "github.com/kubevela/workflow/api/v1alpha1"
	wfContext "github.com/kubevela/workflow/pkg/context"
	"github.com/kubevela/workflow/pkg/tasks/builtin"
	wfTypes "github.com/kubevela/workflow/pkg/types"
	wfUtils "github.com/kubevela/workflow/pkg/utils"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/pkg/oam"
	pkgUtils "github.com/oam-dev/kubevela/pkg/utils"
	"github.com/oam-dev/kubevela/pkg/utils/apply"
	"github.com/oam-dev/kubevela/pkg/workflow/operation"
	wfStep "github.com/oam-dev/kubevela/pkg/workflow/step"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/repository"
	"github.com/kubevela/velaux/pkg/server/event/sync/convert"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	assembler "github.com/kubevela/velaux/pkg/server/interfaces/api/assembler/v1"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// LogSourceResource Read the step logs from the pod stdout.
const LogSourceResource = "Resource"

// LogSourceURL Read the step logs from the URL.
const LogSourceURL = "URL"

// WorkflowService workflow manage api
type WorkflowService interface {
	ListApplicationWorkflow(ctx context.Context, app *model.Application) ([]*apisv1.WorkflowBase, error)
	GetWorkflow(ctx context.Context, app *model.Application, workflowName string) (*model.Workflow, error)
	DetailWorkflow(ctx context.Context, workflow *model.Workflow) (*apisv1.DetailWorkflowResponse, error)
	ListSharedWorkflows(ctx context.Context, envName string) (*apisv1.ListSharedWorkflowsResponse, error)
	GetApplicationDefaultWorkflow(ctx context.Context, app *model.Application) (*model.Workflow, error)
	DeleteWorkflow(ctx context.Context, app *model.Application, workflowName string) error
	DeleteWorkflowByApp(ctx context.Context, app *model.Application) error
	CreateOrUpdateWorkflow(ctx context.Context, app *model.Application, req apisv1.CreateWorkflowRequest) (*apisv1.DetailWorkflowResponse, error)
	UpdateWorkflow(ctx context.Context, workflow *model.Workflow, req apisv1.UpdateWorkflowRequest) (*apisv1.DetailWorkflowResponse, error)
	ListWorkflowRecordsFromEnv(ctx context.Context, app *model.Application, envName string, page, pageSize int) (*apisv1.ListWorkflowRecordsResponse, error)

	GetWorkflowRecord(ctx context.Context, workflow *model.Workflow, recordName string) (*model.WorkflowRecord, error)
	CreateWorkflowRecord(ctx context.Context, appModel *model.Application, app *v1beta1.Application, workflow *model.Workflow) (*model.WorkflowRecord, error)
	ListWorkflowRecords(ctx context.Context, workflow *model.Workflow, page, pageSize int) (*apisv1.ListWorkflowRecordsResponse, error)
	DetailWorkflowRecord(ctx context.Context, workflow *model.Workflow, recordName string) (*apisv1.DetailWorkflowRecordResponse, error)
	SyncWorkflowRecord(ctx context.Context, appKey, recordName string, app *v1beta1.Application, workflowContext map[string]string) error
	ResumeWorkflow(ctx context.Context, appModel *model.Application, workflow *model.Workflow, stepName string) error
	TerminateWorkflow(ctx context.Context, appModel *model.Application, workflow *model.Workflow) error
	RollbackRecord(ctx context.Context, appModel *model.Application, workflow *model.Workflow, recordName, revisionName string) (*apisv1.WorkflowRecordBase, error)
	GetWorkflowRecordLog(ctx context.Context, record *model.WorkflowRecord, step string) (apisv1.GetPipelineRunLogResponse, error)
	GetWorkflowRecordOutput(ctx context.Context, workflow *model.Workflow, record *model.WorkflowRecord, stepName string) (apisv1.GetPipelineRunOutputResponse, error)
	GetWorkflowRecordInput(ctx context.Context, workflow *model.Workflow, record *model.WorkflowRecord, stepName string) (apisv1.GetPipelineRunInputResponse, error)

	CountWorkflow(ctx context.Context, app *model.Application) int64
}

// NewWorkflowService new workflow service
func NewWorkflowService() WorkflowService {
	return &workflowServiceImpl{}
}

type workflowServiceImpl struct {
	Store      datastore.DataStore `inject:"datastore"`
	KubeClient client.Client       `inject:"kubeClient"`
	// ServerKubeClient reads as VelaUX itself, not as the signed-in user: for
	// global shared workflows, which every project may use.
	ServerKubeClient  client.Client     `inject:"serverKubeClient"`
	KubeConfig        *rest.Config      `inject:"kubeConfig"`
	Apply             apply.Applicator  `inject:"apply"`
	EnvService        EnvService        `inject:""`
	EnvBindingService EnvBindingService `inject:""`
}

// DeleteWorkflow delete application workflow
func (w *workflowServiceImpl) DeleteWorkflow(ctx context.Context, app *model.Application, workflowName string) error {
	var workflow = &model.Workflow{
		Name:          workflowName,
		AppPrimaryKey: app.PrimaryKey(),
	}
	var record = model.WorkflowRecord{
		AppPrimaryKey: workflow.AppPrimaryKey,
		WorkflowName:  workflow.Name,
	}
	records, err := w.Store.List(ctx, &record, &datastore.ListOptions{})
	if err != nil {
		klog.Errorf("list workflow %s record failure %s", pkgUtils.Sanitize(workflow.PrimaryKey()), err.Error())
	}
	for _, record := range records {
		if err := w.Store.Delete(ctx, record); err != nil {
			klog.Errorf("delete workflow record %s failure %s", record.PrimaryKey(), err.Error())
		}
	}
	if err := w.Store.Delete(ctx, workflow); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return bcode.ErrWorkflowNotExist
		}
		return err
	}
	return nil
}

func (w *workflowServiceImpl) DeleteWorkflowByApp(ctx context.Context, app *model.Application) error {
	var workflow = &model.Workflow{
		AppPrimaryKey: app.PrimaryKey(),
	}

	workflows, err := w.Store.List(ctx, workflow, &datastore.ListOptions{})
	if err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil
		}
		return err
	}
	for i := range workflows {
		workflow := workflows[i].(*model.Workflow)
		if err := w.Store.Delete(ctx, workflow); err != nil {
			klog.Errorf("delete workflow %s failure %s", workflow.PrimaryKey(), err.Error())
		}
	}
	var record = model.WorkflowRecord{
		AppPrimaryKey: workflow.AppPrimaryKey,
	}
	records, err := w.Store.List(ctx, &record, &datastore.ListOptions{})
	if err != nil {
		klog.Errorf("list workflow %s record failure %s", workflow.PrimaryKey(), err.Error())
	}
	for _, record := range records {
		if err := w.Store.Delete(ctx, record); err != nil {
			klog.Errorf("delete workflow record %s failure %s", record.PrimaryKey(), err.Error())
		}
	}
	return nil
}

func (w *workflowServiceImpl) CreateOrUpdateWorkflow(ctx context.Context, app *model.Application, req apisv1.CreateWorkflowRequest) (*apisv1.DetailWorkflowResponse, error) {
	if req.EnvName == "" {
		return nil, bcode.ErrWorkflowNoEnv
	}
	workflow, err := w.GetWorkflow(ctx, app, req.Name)
	if err != nil && errors.Is(err, datastore.ErrRecordNotExist) {
		return nil, err
	}
	if err := needsLoops(ctx, w.ServerKubeClient, req.Steps); err != nil {
		return nil, err
	}
	modelSteps, err := assembler.CreateWorkflowStepModel(req.Steps)
	if err != nil {
		return nil, err
	}
	if req.Ref != "" {
		if err := w.reachableRef(ctx, req.EnvName, req.Ref); err != nil {
			return nil, err
		}
		modelSteps = nil
	}
	req.Mode, req.SubMode = workflowModes(req.Mode, req.SubMode, req.Ref)
	if workflow != nil {
		workflow.Ref = req.Ref
		workflow.Steps = modelSteps
		workflow.Alias = req.Alias
		workflow.Description = req.Description
		workflow.Default = req.Default
		workflow.Mode.Steps = wfTypesv1alpha1.WorkflowMode(req.Mode)
		workflow.Mode.SubSteps = wfTypesv1alpha1.WorkflowMode(req.SubMode)
		if err := w.Store.Put(ctx, workflow); err != nil {
			return nil, err
		}
	} else {
		// It is allowed to set multiple workflows as default, and only one takes effect.
		workflow = &model.Workflow{
			Steps:         modelSteps,
			Ref:           req.Ref,
			Name:          req.Name,
			Alias:         req.Alias,
			Description:   req.Description,
			Default:       req.Default,
			EnvName:       req.EnvName,
			AppPrimaryKey: app.PrimaryKey(),
			Mode: wfTypesv1alpha1.WorkflowExecuteMode{
				Steps:    wfTypesv1alpha1.WorkflowMode(req.Mode),
				SubSteps: wfTypesv1alpha1.WorkflowMode(req.SubMode),
			},
		}
		klog.Infof("create workflow %s for app %s", pkgUtils.Sanitize(req.Name), pkgUtils.Sanitize(app.PrimaryKey()))
		if err := w.Store.Add(ctx, workflow); err != nil {
			return nil, err
		}
	}
	return w.DetailWorkflow(ctx, workflow)
}

func (w *workflowServiceImpl) UpdateWorkflow(ctx context.Context, workflow *model.Workflow, req apisv1.UpdateWorkflowRequest) (*apisv1.DetailWorkflowResponse, error) {
	if err := needsLoops(ctx, w.ServerKubeClient, req.Steps); err != nil {
		return nil, err
	}
	modeSteps, err := assembler.CreateWorkflowStepModel(req.Steps)
	if err != nil {
		return nil, err
	}
	if req.Ref != "" {
		if err := w.reachableRef(ctx, workflow.EnvName, req.Ref); err != nil {
			return nil, err
		}
	}
	workflow.Description = req.Description
	workflow.Alias = req.Alias
	workflow.Ref = req.Ref
	if req.Ref != "" {
		modeSteps = nil
	}
	req.Mode, req.SubMode = workflowModes(req.Mode, req.SubMode, req.Ref)
	workflow.Mode.Steps = wfTypesv1alpha1.WorkflowMode(req.Mode)
	workflow.Mode.SubSteps = wfTypesv1alpha1.WorkflowMode(req.SubMode)
	// It is allowed to set multiple workflows as default, and only one takes effect.
	if req.Default != nil {
		workflow.Default = req.Default
	}
	if err := repository.UpdateWorkflowSteps(ctx, w.Store, workflow, modeSteps); err != nil {
		return nil, err
	}
	return w.DetailWorkflow(ctx, workflow)
}

// workflowModes are the modes a workflow is stored with: as given, an empty
// mode taken as StepByStep and an empty sub-mode as DAG, except for a workflow
// referencing a shared one, where empty means the shared one's.
func workflowModes(mode, subMode, ref string) (string, string) {
	if ref != "" {
		return mode, subMode
	}
	if mode == "" {
		mode = string(workflowv1alpha1.WorkflowModeStep)
	}
	if subMode == "" {
		subMode = string(workflowv1alpha1.WorkflowModeDAG)
	}
	return mode, subMode
}

// DetailWorkflow detail workflow. A workflow referencing a shared Workflow
// shows that Workflow's steps and modes as they are now.
func (w *workflowServiceImpl) DetailWorkflow(ctx context.Context, workflow *model.Workflow) (*apisv1.DetailWorkflowResponse, error) {
	base := assembler.ConvertWorkflowBase(workflow)
	if workflow.Ref != "" {
		shared, scope, err := w.sharedWorkflow(ctx, workflow.EnvName, workflow.Ref)
		if err != nil {
			return nil, err
		}
		base.SharedScope = scope
		steps, err := convert.FromCRWorkflowSteps(shared.Steps)
		if err != nil {
			return nil, err
		}
		base.Steps = nil
		for _, step := range steps {
			base.Steps = append(base.Steps, assembler.ConvertFromWorkflowStepModel(step))
		}
		if shared.Mode != nil {
			base.SharedMode = string(shared.Mode.Steps)
			base.SharedSubMode = string(shared.Mode.SubSteps)
		}
	}
	return &apisv1.DetailWorkflowResponse{WorkflowBase: base}, nil
}

// sharedWorkflow is the Workflow named ref that a workflow of the environment
// named envName runs. Its scope says where it was found.
func (w *workflowServiceImpl) sharedWorkflow(ctx context.Context, envName, ref string) (*wfTypesv1alpha1.Workflow, string, error) {
	env, err := repository.GetEnv(ctx, w.Store, envName)
	if err != nil {
		return nil, "", err
	}
	projectNs, err := projectNamespace(ctx, w.Store, env.Project)
	if err != nil {
		return nil, "", err
	}
	return findSharedWorkflow(ctx, w.KubeClient, w.ServerKubeClient, env.Namespace, projectNs, ref)
}

// reachableRef refuses a ref to a shared Workflow that a workflow of the
// environment named envName could not run, saying why, so that what is saved is
// what deploys.
func (w *workflowServiceImpl) reachableRef(ctx context.Context, envName, ref string) error {
	_, scope, err := w.sharedWorkflow(ctx, envName, ref)
	if err == nil && scope == sharedScopeGlobal {
		return needsWorkflows(ctx, w.ServerKubeClient, func(c apisv1.ControllerCapabilities) bool { return c.GlobalSharedWorkflows })
	}
	if !errors.Is(err, bcode.ErrSharedWorkflowNotFound) {
		return err
	}
	env, err := repository.GetEnv(ctx, w.Store, envName)
	if err != nil {
		return err
	}
	projectNs, err := projectNamespace(ctx, w.Store, env.Project)
	if err != nil {
		return err
	}
	shared := &wfTypesv1alpha1.Workflow{}
	if w.KubeClient.Get(ctx, types.NamespacedName{Namespace: projectNs, Name: ref}, shared) == nil {
		return bcode.ErrSharedWorkflowUnreachable.SetMessage(fmt.Sprintf(
			"shared workflow %s is not reachable from environment %s: a project's shared workflows serve only environments in the project's namespace (%s); reference a global shared workflow instead, or use an environment in namespace %s",
			ref, envName, projectNs, projectNs))
	}
	return bcode.ErrSharedWorkflowUnreachable.SetMessage(fmt.Sprintf(
		"shared workflow %s is not found in environment %s's namespace (%s) or the system namespace", ref, envName, env.Namespace))
}

// ListSharedWorkflows lists the shared Workflows a workflow of the environment
// named envName can reference: the project's and the global ones. Where the
// environment's Applications run outside the project's namespace, KubeVela
// cannot find the project's, so they are listed as unavailable and hide no
// global one.
func (w *workflowServiceImpl) ListSharedWorkflows(ctx context.Context, envName string) (*apisv1.ListSharedWorkflowsResponse, error) {
	env, err := repository.GetEnv(ctx, w.Store, envName)
	if err != nil {
		return nil, err
	}
	projectNs, err := projectNamespace(ctx, w.Store, env.Project)
	if err != nil {
		return nil, err
	}
	shared, unavailable, err := listSharedWorkflows(ctx, w.KubeClient, w.ServerKubeClient, projectNs)
	if err != nil {
		return nil, err
	}
	outside := env.Namespace != projectNs
	if outside {
		for i := range shared {
			shared[i].Hidden = false
		}
	}
	return &apisv1.ListSharedWorkflowsResponse{Workflows: shared, GlobalUnavailable: unavailable, ProjectUnavailable: outside, ProjectNamespace: projectNs}, nil
}

// GetWorkflow get workflow model
func (w *workflowServiceImpl) GetWorkflow(ctx context.Context, app *model.Application, workflowName string) (*model.Workflow, error) {
	return repository.GetWorkflowForApp(ctx, w.Store, app, workflowName)
}

// ListApplicationWorkflow list application workflows
func (w *workflowServiceImpl) ListApplicationWorkflow(ctx context.Context, app *model.Application) ([]*apisv1.WorkflowBase, error) {
	var workflow = model.Workflow{
		AppPrimaryKey: app.PrimaryKey(),
	}
	workflows, err := w.Store.List(ctx, &workflow, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	var list []*apisv1.WorkflowBase
	for _, workflow := range workflows {
		wm := workflow.(*model.Workflow)
		base := assembler.ConvertWorkflowBase(wm)
		list = append(list, &base)
	}
	return list, nil
}

// GetApplicationDefaultWorkflow get application default workflow
func (w *workflowServiceImpl) GetApplicationDefaultWorkflow(ctx context.Context, app *model.Application) (*model.Workflow, error) {
	var defaultEnable = true
	var workflow = model.Workflow{
		AppPrimaryKey: app.PrimaryKey(),
		Default:       &defaultEnable,
	}
	workflows, err := w.Store.List(ctx, &workflow, &datastore.ListOptions{})
	if err != nil {
		return nil, err
	}
	if len(workflows) > 0 {
		return workflows[0].(*model.Workflow), nil
	}
	return nil, bcode.ErrWorkflowNoDefault
}

// ListWorkflowRecords list workflow record
func (w *workflowServiceImpl) ListWorkflowRecords(ctx context.Context, workflow *model.Workflow, page, pageSize int) (*apisv1.ListWorkflowRecordsResponse, error) {
	var record = model.WorkflowRecord{
		AppPrimaryKey: workflow.AppPrimaryKey,
		WorkflowName:  workflow.Name,
	}
	records, err := w.Store.List(ctx, &record, &datastore.ListOptions{Page: page, PageSize: pageSize, SortBy: []datastore.SortOption{
		{Key: keyCreateTime, Order: datastore.SortOrderAscending},
	}})
	if err != nil {
		return nil, err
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
	count, err := w.Store.Count(ctx, &record, nil)
	if err != nil {
		return nil, err
	}
	resp.Total = count

	return resp, nil
}

// ListWorkflowRecords list workflow record
func (w *workflowServiceImpl) ListWorkflowRecordsFromEnv(ctx context.Context, app *model.Application, envName string, page, pageSize int) (*apisv1.ListWorkflowRecordsResponse, error) {
	var workflow = model.Workflow{
		AppPrimaryKey: app.PrimaryKey(),
	}

	resList, err := w.Store.List(ctx, &workflow, &datastore.ListOptions{
		FilterOptions: datastore.FilterOptions{
			In: []datastore.InQueryOption{{Key: "envName", Values: []string{envName}}},
		},
	})
	if err != nil {
		return nil, err
	}

	var wfNames []string
	for _, workflow := range resList {
		wm := workflow.(*model.Workflow)
		wfNames = append(wfNames, wm.Name)
	}

	var record = model.WorkflowRecord{
		AppPrimaryKey: app.Name,
	}

	filterOptions := datastore.FilterOptions{In: []datastore.InQueryOption{{Key: "workflowName", Values: wfNames}}}
	records, err := w.Store.List(ctx, &record, &datastore.ListOptions{Page: page, PageSize: pageSize, SortBy: []datastore.SortOption{
		{Key: keyCreateTime, Order: datastore.SortOrderDescending}},
		FilterOptions: filterOptions,
	})
	if err != nil {
		return nil, err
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

	count, err := w.Store.Count(ctx, &record, &filterOptions)
	if err != nil {
		return nil, err
	}
	resp.Total = count

	return resp, nil
}

// DetailWorkflowRecord get workflow record detail with name
func (w *workflowServiceImpl) DetailWorkflowRecord(ctx context.Context, workflow *model.Workflow, recordName string) (*apisv1.DetailWorkflowRecordResponse, error) {
	var record = model.WorkflowRecord{
		AppPrimaryKey: workflow.AppPrimaryKey,
		WorkflowName:  workflow.Name,
		Name:          recordName,
	}
	err := w.Store.Get(ctx, &record)
	if err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrWorkflowRecordNotExist
		}
		return nil, err
	}

	var revision = model.ApplicationRevision{
		AppPrimaryKey: record.AppPrimaryKey,
		Version:       record.RevisionPrimaryKey,
	}
	err = w.Store.Get(ctx, &revision)
	if err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrApplicationRevisionNotExist
		}
		return nil, err
	}

	return &apisv1.DetailWorkflowRecordResponse{
		WorkflowRecord: *assembler.ConvertFromRecordModel(&record),
		DeployTime:     revision.CreateTime,
		DeployUser:     revision.DeployUser,
		Note:           revision.Note,
		TriggerType:    revision.TriggerType,
	}, nil
}

// nolint:gocyclo
func (w *workflowServiceImpl) SyncWorkflowRecord(ctx context.Context, appPrimaryKey, recordName string, app *v1beta1.Application, workflowContext map[string]string) error {
	// get workflow record
	r := &model.WorkflowRecord{
		Name:          recordName,
		AppPrimaryKey: appPrimaryKey,
	}
	if err := w.Store.Get(ctx, r); err != nil {
		return err
	}
	if r.AppPrimaryKey != appPrimaryKey {
		klog.Warningf("workflow record %s belongs to application %s, not %s; not synced", r.Name, pkgUtils.Sanitize(r.AppPrimaryKey), pkgUtils.Sanitize(appPrimaryKey))
		return nil
	}
	records := []*model.WorkflowRecord{r}
	// if the workflow is restarted, sync the old unfinished workflow record
	unfinished := &model.WorkflowRecord{
		Finished:      "false",
		AppPrimaryKey: appPrimaryKey,
	}
	// list all unfinished workflow records and sync with revision
	unfinishedRecords, err := w.Store.List(ctx, unfinished, &datastore.ListOptions{})
	if err != nil {
		return err
	}
	for _, item := range unfinishedRecords {
		record := item.(*model.WorkflowRecord)
		if record.Name != recordName {
			records = append(records, record)
		}
	}
	for _, record := range records {
		revision := &model.ApplicationRevision{AppPrimaryKey: appPrimaryKey, Version: record.RevisionPrimaryKey}
		if err := w.Store.Get(ctx, revision); err != nil {
			if errors.Is(err, datastore.ErrRecordNotExist) {
				// If the application revision is not exist, the record do not need be synced
				record.Finished = True
				record.Status = model.RevisionStatusFail
				if err := w.Store.Put(ctx, record); err != nil {
					return fmt.Errorf("failed to set the record status to terminated: %s", err.Error())
				}
				return bcode.ErrApplicationRevisionNotExist
			}
			return err
		}
		// sync from application status
		if record.Name == recordName {
			if err := w.syncRecordFromApplicationStatus(ctx, app, record, revision, workflowContext); err != nil {
				klog.Errorf("failed to sync workflow record %s from application status %s", record.Name, err.Error())
			}
			continue
		}
		if revision.RevisionCRName != "" && record.CreateTime.Before(r.CreateTime) {
			// sync from application revision
			if err := w.syncRecordFromApplicationRevision(ctx, record, revision); err != nil {
				klog.Errorf("failed to sync workflow record %s from application revision %s", record.Name, err.Error())
			}
		}
	}

	return nil
}

func (w *workflowServiceImpl) syncRecordFromApplicationStatus(ctx context.Context, app *v1beta1.Application, record *model.WorkflowRecord, revision *model.ApplicationRevision, workflowContext map[string]string) error {
	if app == nil || app.Annotations == nil || app.Status.Workflow == nil {
		return nil
	}

	if workflowContext != nil {
		record.ContextValue = workflowContext
	}

	status := app.Status.Workflow
	record.Status = string(status.Phase)
	record.Message = status.Message
	record.Mode = status.Mode

	if cb := app.Status.Workflow.ContextBackend; cb != nil && workflowContext == nil && cb.Namespace != "" && cb.Name != "" {
		// The sync has no caller, so VelaUX reads the context itself.
		var cm corev1.ConfigMap
		if err := w.KubeClient.Get(utils.AsVelaUXAdmin(ctx), types.NamespacedName{Namespace: cb.Namespace, Name: cb.Name}, &cm); err != nil {
			klog.Errorf("failed to load the context values of the application %s:%s", app.Name, err.Error())
		}
		record.ContextValue = cm.Data
	}

	stepStatus := make(map[string]model.StepStatus, 0)
	workflowStepStatus := make([]model.WorkflowStepStatus, 0)
	stepAlias := make(map[string]string)
	for _, step := range record.Steps {
		stepAlias[step.Name] = step.Alias
		for _, sub := range step.SubStepsStatus {
			stepAlias[sub.Name] = sub.Alias
		}
	}
	loops := w.loopSteps(ctx, app)
	loopStatus := make(map[string]model.WorkflowStepStatus)
	for _, step := range status.Steps {
		stepStatus[step.Name] = convert.FromCRWorkflowStepStatus(step.StepStatus, stepAlias[step.Name])
		wStatus := model.WorkflowStepStatus{StepStatus: stepStatus[step.Name]}
		if spec, ok := loops[step.Name]; ok {
			wStatus.Loop, wStatus.SubStepsStatus = loopPasses(spec, step, record.ContextValue)
			loopStatus[step.Name] = wStatus
			workflowStepStatus = append(workflowStepStatus, wStatus)
			continue
		}
		for _, sub := range step.SubStepsStatus {
			stepStatus[sub.Name] = convert.FromCRWorkflowStepStatus(sub, stepAlias[sub.Name])
			wStatus.SubStepsStatus = append(wStatus.SubStepsStatus, stepStatus[sub.Name])
		}
		workflowStepStatus = append(workflowStepStatus, wStatus)
	}
	for i, step := range record.Steps {
		if l, ok := loopStatus[step.Name]; ok {
			record.Steps[i] = l
			continue
		}
		if s, ok := stepStatus[step.Name]; ok {
			record.Steps[i].StepStatus = s
		} else {
			record.Steps[i].StepStatus = resetStepStatus(step.StepStatus)
		}
		for j, sub := range step.SubStepsStatus {
			if s, ok := stepStatus[sub.Name]; ok {
				record.Steps[i].SubStepsStatus[j] = s
			} else {
				record.Steps[i].SubStepsStatus[j] = resetStepStatus(sub)
			}
		}
	}

	// the auto generated workflow steps should be sync
	if (len(record.Steps) == 0) && len(status.Steps) > 0 {
		record.Steps = append(record.Steps, workflowStepStatus...)
	}

	record.Finished = strconv.FormatBool(status.Finished)
	record.EndTime = status.EndTime.Time
	if err := w.Store.Put(ctx, record); err != nil {
		return err
	}

	revision.Status = generateRevisionStatus(status.Phase)
	if app.Status.LatestRevision != nil && revision.RevisionCRName == "" {
		revision.RevisionCRName = app.Status.LatestRevision.Name
	}
	if err := w.Store.Put(ctx, revision); err != nil {
		klog.ErrorS(err, "failed to update application revision status", "revision", revision.Version)
		return err
	}

	if record.Finished == True {
		klog.InfoS("successfully sync workflow status", "oam app name", app.Name, "workflow name", record.WorkflowName, "record name", record.Name, "status", record.Status, "sync source", app.Name)
	}
	return nil
}

// loopSteps are the Application's forEach steps by name, from the spec the
// controller runs: its own steps, or those of the Workflow it references.
func (w *workflowServiceImpl) loopSteps(ctx context.Context, app *v1beta1.Application) map[string]wfTypesv1alpha1.WorkflowStep {
	if app.Spec.Workflow == nil {
		return nil
	}
	steps := app.Spec.Workflow.Steps
	if ref := app.Spec.Workflow.Ref; ref != "" {
		wf, err := wfStep.GetRefWorkflow(ctx, w.KubeClient, app.Namespace, ref)
		if err != nil {
			klog.Errorf("failed to read the workflow %s of the application %s: %s", ref, app.Name, err.Error())
			return nil
		}
		steps = wf.Steps
	}
	loops := make(map[string]wfTypesv1alpha1.WorkflowStep)
	for _, s := range steps {
		if s.ForEach != nil {
			loops[s.Name] = s
		}
	}
	return loops
}

// loopPasses is a forEach step's loop status and its passes: each sub-step the
// engine ran, with the item it ran for and the alias of the body step it repeats.
// The items, and a keyed loop's labels, are the ones the engine stored in the
// workflow context.
func loopPasses(spec wfTypesv1alpha1.WorkflowStep, status workflowv1alpha1.WorkflowStepStatus, contextValue map[string]string) (*model.LoopStatus, []model.StepStatus) {
	loop := &model.LoopStatus{Mode: loopMode(spec.ForEach)}
	if pinned := contextValue[builtin.PinnedItemsKey(status.ID)]; pinned != "" {
		if err := json.Unmarshal([]byte(pinned), &loop.Items); err != nil {
			klog.Errorf("failed to decode the items of the forEach step %s: %s", spec.Name, err.Error())
		}
	}
	loop.Labels = builtin.ItemLabels(func(paths ...string) string {
		return contextValue[strings.Join(paths, ".")]
	}, status.ID)
	passes := make([]model.StepStatus, 0, len(status.SubStepsStatus))
	for _, sub := range status.SubStepsStatus {
		template, _ := builtin.IterationTemplate(spec, loop.Labels, sub.Name)
		alias := template.Name
		if template.Meta != nil && template.Meta.Alias != "" {
			alias = template.Meta.Alias
		}
		pass := convert.FromCRWorkflowStepStatus(sub, alias)
		if index, ok := builtin.IterationIndex(spec, loop.Labels, sub.Name); ok {
			pass.Iteration = &index
		}
		passes = append(passes, pass)
	}
	return loop, passes
}

func loopMode(forEach *wfTypesv1alpha1.ForEach) wfTypesv1alpha1.WorkflowMode {
	if forEach.Mode == "" {
		return workflowv1alpha1.WorkflowModeStep
	}
	return forEach.Mode
}

func resetStepStatus(status model.StepStatus) model.StepStatus {
	status.Phase = ""
	status.Message = ""
	status.LastExecuteTime = time.Time{}
	status.FirstExecuteTime = time.Time{}
	return status
}

func (w *workflowServiceImpl) syncRecordFromApplicationRevision(ctx context.Context, record *model.WorkflowRecord, revision *model.ApplicationRevision) error {
	var appRevision v1beta1.ApplicationRevision
	if revision.RevisionCRName == "" {
		return nil
	}
	if err := w.KubeClient.Get(ctx, types.NamespacedName{Namespace: record.Namespace, Name: revision.RevisionCRName}, &appRevision); err != nil {
		if apierrors.IsNotFound(err) {
			klog.Warningf("can't find the application revision %s/%s, set the record status to terminated", revision.RevisionCRName, record.Namespace)
			record.Finished = True
			record.Status = model.RevisionStatusTerminated
			if err := w.Store.Put(ctx, record); err != nil {
				return fmt.Errorf(("failed to set the record status to terminated: %s"), err.Error())
			}
		}
		return fmt.Errorf(("failed to get the application revision: %s"), err.Error())
	}
	if appRevision.Status.Workflow != nil {
		appRevision.Spec.Application.Status.Workflow = appRevision.Status.Workflow
		if !appRevision.Spec.Application.Status.Workflow.Finished {
			appRevision.Spec.Application.Status.Workflow.Finished = true
			appRevision.Spec.Application.Status.Workflow.Terminated = true
		}
		phase := appRevision.Spec.Application.Status.Workflow.Phase
		if phase != workflowv1alpha1.WorkflowStateFailed && phase != workflowv1alpha1.WorkflowStateSucceeded {
			appRevision.Spec.Application.Status.Workflow.Phase = workflowv1alpha1.WorkflowStateTerminated
		}
	}
	return w.syncRecordFromApplicationStatus(ctx, &appRevision.Spec.Application, record, revision, appRevision.Status.WorkflowContext)
}

func generateRevisionStatus(phase workflowv1alpha1.WorkflowRunPhase) string {
	switch phase {
	case workflowv1alpha1.WorkflowStateFailed:
		return model.RevisionStatusFail
	case workflowv1alpha1.WorkflowStateSucceeded:
		return model.RevisionStatusComplete
	case workflowv1alpha1.WorkflowStateTerminated:
		return model.RevisionStatusTerminated
	default:
		return model.RevisionStatusRunning
	}
}

func (w *workflowServiceImpl) CreateWorkflowRecord(ctx context.Context, appModel *model.Application, app *v1beta1.Application, workflow *model.Workflow) (*model.WorkflowRecord, error) {
	if app.Annotations == nil {
		return nil, fmt.Errorf("empty annotations in application")
	}
	if app.Annotations[oam.AnnotationPublishVersion] == "" {
		return nil, fmt.Errorf("failed to get record version from application")
	}
	if app.Annotations[oam.AnnotationDeployVersion] == "" {
		return nil, fmt.Errorf("failed to get deploy version from application")
	}
	steps := make([]model.WorkflowStepStatus, len(workflow.Steps))
	for i, step := range workflow.Steps {
		subStatus := make([]model.StepStatus, 0)
		var loop *model.LoopStatus
		if step.ForEach != nil {
			loop = &model.LoopStatus{Mode: loopMode(step.ForEach)}
		}
		for _, sub := range step.SubSteps {
			if loop != nil {
				break
			}
			subStatus = append(subStatus, model.StepStatus{
				Name:  sub.Name,
				Alias: sub.Alias,
				Type:  sub.Type,
			})
		}
		steps[i] = model.WorkflowStepStatus{
			StepStatus: model.StepStatus{
				Name:  step.Name,
				Alias: step.Alias,
				Type:  step.Type,
			},
			SubStepsStatus: subStatus,
			Loop:           loop,
		}
	}

	workflowRecord := &model.WorkflowRecord{
		WorkflowName:       workflow.Name,
		WorkflowAlias:      workflow.Alias,
		AppPrimaryKey:      appModel.PrimaryKey(),
		RevisionPrimaryKey: app.Annotations[oam.AnnotationDeployVersion],
		Name:               app.Annotations[oam.AnnotationPublishVersion],
		Namespace:          app.Namespace,
		Finished:           "false",
		StartTime:          time.Now(),
		Steps:              steps,
		Status:             string(workflowv1alpha1.WorkflowStateInitializing),
	}

	if err := w.Store.Add(ctx, workflowRecord); err != nil {
		return nil, fmt.Errorf("failed to create the workflow record %s: %w", workflowRecord.Name, err)
	}

	if err := resetRevisionsAndRecords(ctx, w.Store, appModel.PrimaryKey(), workflow.Name, app.Annotations[oam.AnnotationDeployVersion], app.Annotations[oam.AnnotationPublishVersion]); err != nil {
		return workflowRecord, err
	}

	return workflowRecord, nil
}

func resetRevisionsAndRecords(ctx context.Context, ds datastore.DataStore, appName, workflowName, skipRevision, skipRecord string) error {
	// set revision status' status to terminate
	var revision = model.ApplicationRevision{
		AppPrimaryKey: appName,
		Status:        model.RevisionStatusRunning,
	}
	// list all running revisions
	revisions, err := ds.List(ctx, &revision, &datastore.ListOptions{})
	if err != nil {
		return err
	}
	for _, raw := range revisions {
		revision, ok := raw.(*model.ApplicationRevision)
		if ok {
			if revision.Version == skipRevision {
				continue
			}
			revision.Status = model.RevisionStatusTerminated
			if err := ds.Put(ctx, revision); err != nil {
				klog.Info("failed to set rest revisions' status to terminate", "app name", appName, "revision version", revision.Version, "error", err)
			}
			klog.Info("set rest revisions' status to terminate", "app name", appName, "revision version", revision.Version)
		}
	}

	// set rest records' status to terminate
	var record = model.WorkflowRecord{
		WorkflowName:  workflowName,
		AppPrimaryKey: appName,
		Finished:      "false",
	}
	// list all unfinished workflow records
	records, err := ds.List(ctx, &record, &datastore.ListOptions{})
	if err != nil {
		return err
	}
	for _, raw := range records {
		record, ok := raw.(*model.WorkflowRecord)
		if ok {
			if record.Name == skipRecord {
				continue
			}
			record.Status = model.RevisionStatusTerminated
			record.Finished = True
			for i, step := range record.Steps {
				if step.Phase == workflowv1alpha1.WorkflowStepPhaseRunning {
					record.Steps[i].Phase = model.WorkflowStepPhaseStopped
				}
			}
			if err := ds.Put(ctx, record); err != nil {
				klog.Info("failed to set rest records' status to terminate", "app name", appName, "workflow name", record.WorkflowName, "record name", record.Name, "error", err)
			}
			klog.Info("set rest records' status to terminate", "app name", appName, "workflow name", record.WorkflowName, "record name", record.Name)
		}
	}

	return nil
}

func (w *workflowServiceImpl) CountWorkflow(ctx context.Context, app *model.Application) int64 {
	count, err := w.Store.Count(ctx, &model.Workflow{AppPrimaryKey: app.PrimaryKey()}, &datastore.FilterOptions{})
	if err != nil {
		klog.Errorf("count app %s workflow failure %s", app.PrimaryKey(), err.Error())
	}
	return count
}

func (w *workflowServiceImpl) GetWorkflowRecord(ctx context.Context, workflow *model.Workflow, recordName string) (*model.WorkflowRecord, error) {
	var record = &model.WorkflowRecord{
		AppPrimaryKey: workflow.AppPrimaryKey,
		WorkflowName:  workflow.Name,
		Name:          recordName,
	}
	res, err := w.Store.List(ctx, record, nil)
	if err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return nil, bcode.ErrWorkflowRecordNotExist
	}
	return res[0].(*model.WorkflowRecord), nil
}

func (w *workflowServiceImpl) ResumeWorkflow(ctx context.Context, appModel *model.Application, workflow *model.Workflow, stepName string) error {
	oamApp, err := w.checkRecordRunning(ctx, appModel, workflow.EnvName)
	if err != nil {
		return err
	}

	return operation.ResumeWorkflow(ctx, w.KubeClient, oamApp, stepName)
}

// TerminateWorkflow ends the environment's run whatever it is doing, waiting
// or executing, as vela workflow terminate does; a run that has finished has
// nothing to end.
func (w *workflowServiceImpl) TerminateWorkflow(ctx context.Context, appModel *model.Application, workflow *model.Workflow) error {
	oamApp, err := w.deployedApplication(ctx, appModel, workflow.EnvName)
	if err != nil {
		return err
	}
	status := oamApp.Status.Workflow
	if status == nil || status.Terminated || status.Finished {
		return bcode.ErrWorkflowNotTerminable
	}
	return operation.TerminateWorkflow(ctx, w.KubeClient, oamApp)
}

func (w *workflowServiceImpl) RollbackRecord(ctx context.Context, appModel *model.Application, workflow *model.Workflow, recordName, revisionVersion string) (*apisv1.WorkflowRecordBase, error) {
	if revisionVersion == "" {
		// find the latest complete revision version
		var revision = model.ApplicationRevision{
			AppPrimaryKey: appModel.Name,
			Status:        model.RevisionStatusComplete,
			WorkflowName:  workflow.Name,
			EnvName:       workflow.EnvName,
		}
		revisions, err := w.Store.List(ctx, &revision, &datastore.ListOptions{
			Page:     1,
			PageSize: 1,
			SortBy:   []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}},
		})
		if err != nil {
			return nil, err
		}
		if len(revisions) == 0 {
			return nil, bcode.ErrApplicationNoReadyRevision
		}
		revisionVersion = cast.ToString(revisions[0].Index()["version"])
		klog.Infof("select lastest complete revision %s", revisionVersion)
	}

	var record = &model.WorkflowRecord{
		AppPrimaryKey: appModel.PrimaryKey(),
		Name:          recordName,
	}
	if err := w.Store.Get(ctx, record); err != nil {
		return nil, err
	}

	oamApp, err := w.checkRecordRunning(ctx, appModel, workflow.EnvName)
	if err != nil {
		return nil, err
	}

	var originalRevision = &model.ApplicationRevision{
		AppPrimaryKey: appModel.Name,
		Version:       record.RevisionPrimaryKey,
	}
	if err := w.Store.Get(ctx, originalRevision); err != nil {
		return nil, err
	}

	var rollbackRevision = &model.ApplicationRevision{
		AppPrimaryKey: appModel.Name,
		Version:       revisionVersion,
	}
	if err := w.Store.Get(ctx, rollbackRevision); err != nil {
		return nil, err
	}

	// update the original revision status to rollback
	originalRevision.Status = model.RevisionStatusRollback
	originalRevision.RollbackVersion = revisionVersion
	originalRevision.UpdateTime = time.Now()
	if err := w.Store.Put(ctx, originalRevision); err != nil {
		return nil, err
	}

	rollBackApp := &v1beta1.Application{}
	if err := yaml.Unmarshal([]byte(rollbackRevision.ApplyAppConfig), rollBackApp); err != nil {
		return nil, err
	}
	// replace the application spec
	oamApp.Spec.Components = rollBackApp.Spec.Components
	oamApp.Spec.Policies = rollBackApp.Spec.Policies
	if oamApp.Annotations == nil {
		oamApp.Annotations = make(map[string]string)
	}
	newRecordName := utils.GenerateVersion(record.WorkflowName)
	oamApp.Annotations[oam.AnnotationDeployVersion] = revisionVersion
	oamApp.Annotations[oam.AnnotationPublishVersion] = newRecordName
	// create a new workflow record
	newRecord, err := w.CreateWorkflowRecord(ctx, appModel, oamApp, workflow)
	if err != nil {
		return nil, err
	}

	if err := w.Apply.Apply(ctx, oamApp); err != nil {
		// rollback error case
		if err := w.Store.Delete(ctx, &model.WorkflowRecord{Name: newRecordName}); err != nil {
			klog.Error(err, "failed to delete record", newRecordName)
		}
		return nil, err
	}

	return &assembler.ConvertFromRecordModel(newRecord).WorkflowRecordBase, nil
}

// checkRecordRunning is the environment's deployed Application, refusing one
// whose workflow is executing: it can be resumed or rolled back only once it
// waits or has stopped.
func (w *workflowServiceImpl) checkRecordRunning(ctx context.Context, appModel *model.Application, envName string) (*v1beta1.Application, error) {
	oamApp, err := w.deployedApplication(ctx, appModel, envName)
	if err != nil {
		return nil, err
	}
	if oamApp.Status.Workflow != nil && !oamApp.Status.Workflow.Suspend && !oamApp.Status.Workflow.Terminated && !oamApp.Status.Workflow.Finished {
		return nil, fmt.Errorf("workflow is still running, can not operate a running workflow")
	}
	return oamApp, nil
}

// deployedApplication is the Application the environment named envName runs
// app as.
func (w *workflowServiceImpl) deployedApplication(ctx context.Context, appModel *model.Application, envName string) (*v1beta1.Application, error) {
	oamApp := &v1beta1.Application{}
	env, err := w.EnvService.GetEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	envbinding, err := w.EnvBindingService.GetEnvBinding(ctx, appModel, envName)
	if err != nil {
		return nil, err
	}
	name := envbinding.AppDeployName
	if name == "" {
		name = appModel.Name
	}
	if err := w.KubeClient.Get(ctx, types.NamespacedName{Name: name, Namespace: env.Namespace}, oamApp); err != nil {
		return nil, err
	}
	oamApp.SetGroupVersionKind(v1beta1.ApplicationKindVersionKind)
	return oamApp, nil
}

func (w *workflowServiceImpl) GetWorkflowRecordLog(ctx context.Context, record *model.WorkflowRecord, step string) (apisv1.GetPipelineRunLogResponse, error) {
	if len(record.ContextValue) == 0 {
		return apisv1.GetPipelineRunLogResponse{}, nil
	}
	logConfig, err := getLogConfigFromStep(record.ContextValue, step)
	if err != nil {
		if strings.Contains(err.Error(), "no log config found") {
			return apisv1.GetPipelineRunLogResponse{
				StepBase: getWorkflowStepBase(*record, step),
				Log:      "",
			}, nil
		}
		return apisv1.GetPipelineRunLogResponse{}, err
	}
	var logs string
	var source string
	if logConfig.Source != nil {
		if len(logConfig.Source.Resources) > 0 {
			source = LogSourceResource
			logs, err = getResourceLogs(ctx, w.KubeConfig, w.KubeClient, logConfig.Source.Resources, nil)
			if err != nil {
				return apisv1.GetPipelineRunLogResponse{LogSource: source}, err
			}
		}
		if logConfig.Source.URL != "" {
			source = LogSourceURL
			var logsBuilder strings.Builder
			readCloser, err := wfUtils.GetLogsFromURL(ctx, logConfig.Source.URL)
			if err != nil {
				klog.Errorf("get logs from url %s failed: %v", logConfig.Source.URL, err)
				return apisv1.GetPipelineRunLogResponse{LogSource: source}, bcode.ErrReadSourceLog
			}
			//nolint:errcheck
			defer func() {
				_ = readCloser.Close()
			}()
			if _, err := io.Copy(&logsBuilder, readCloser); err != nil {
				klog.Errorf("copy logs from url %s failed: %v", logConfig.Source.URL, err)
				return apisv1.GetPipelineRunLogResponse{LogSource: source}, bcode.ErrReadSourceLog
			}
			logs = logsBuilder.String()
		}
	}
	return apisv1.GetPipelineRunLogResponse{
		LogSource: source,
		StepBase:  getWorkflowStepBase(*record, step),
		Log:       logs,
	}, nil
}

func (w *workflowServiceImpl) GetWorkflowRecordOutput(_ context.Context, workflow *model.Workflow, record *model.WorkflowRecord, stepName string) (apisv1.GetPipelineRunOutputResponse, error) {
	outputsSpec := make(map[string]wfTypesv1alpha1.StepOutputs)
	stepOutputs := make([]apisv1.StepOutputBase, 0)

	for _, step := range workflow.Steps {
		if step.Outputs != nil {
			outputsSpec[step.Name] = step.Outputs
		}
		for _, sub := range step.SubSteps {
			if sub.Outputs != nil {
				outputsSpec[sub.Name] = sub.Outputs
			}
		}
	}

	ctxBackend := record.ContextValue
	if ctxBackend == nil {
		return apisv1.GetPipelineRunOutputResponse{}, nil
	}
	v, err := getDataFromContext(ctxBackend)
	if err != nil {
		klog.Errorf("get data from context backend failed: %v", err)
		return apisv1.GetPipelineRunOutputResponse{}, bcode.ErrGetContextBackendData
	}
	for _, s := range record.Steps {
		if stepName != "" && s.Name != stepName {
			subStepStatus, ok := haveSubStep(s, stepName)
			if !ok {
				continue
			}
			subVars := getStepOutputs(convertWorkflowStep(*subStepStatus), outputsSpec, v)
			stepOutputs = append(stepOutputs, subVars)
			break
		}
		stepOutputs = append(stepOutputs, getStepOutputs(convertWorkflowStep(s.StepStatus), outputsSpec, v))
		for _, sub := range s.SubStepsStatus {
			stepOutputs = append(stepOutputs, getStepOutputs(convertWorkflowStep(sub), outputsSpec, v))
		}
		if stepName != "" && s.Name == stepName {
			// already found the step
			break
		}
	}
	return apisv1.GetPipelineRunOutputResponse{StepOutputs: stepOutputs}, nil
}

func (w *workflowServiceImpl) GetWorkflowRecordInput(_ context.Context, workflow *model.Workflow, record *model.WorkflowRecord, stepName string) (apisv1.GetPipelineRunInputResponse, error) {
	// valueFromStep know which step the value came from
	valueFromStep := make(map[string]string)
	inputsSpec := make(map[string]wfTypesv1alpha1.StepInputs)
	stepInputs := make([]apisv1.StepInputBase, 0)

	for _, step := range workflow.Steps {
		if step.Inputs != nil {
			inputsSpec[step.Name] = step.Inputs
		}
		if step.Outputs != nil {
			for _, o := range step.Outputs {
				valueFromStep[o.Name] = step.Name
			}
		}
		for _, sub := range step.SubSteps {
			if sub.Inputs != nil {
				inputsSpec[sub.Name] = sub.Inputs
			}
			if sub.Outputs != nil {
				for _, o := range sub.Outputs {
					valueFromStep[o.Name] = sub.Name
				}
			}
		}
	}

	ctxBackend := record.ContextValue
	if ctxBackend == nil {
		return apisv1.GetPipelineRunInputResponse{}, nil
	}
	v, err := getDataFromContext(ctxBackend)
	if err != nil {
		klog.Errorf("get data from context backend failed: %v", err)
		return apisv1.GetPipelineRunInputResponse{}, bcode.ErrGetContextBackendData
	}
	for _, s := range record.Steps {
		if stepName != "" && s.Name != stepName {
			subStepStatus, ok := haveSubStep(s, stepName)
			if !ok {
				continue
			}
			subVars := getStepInputs(convertWorkflowStep(*subStepStatus), inputsSpec, v, valueFromStep)
			stepInputs = append(stepInputs, subVars)
			break
		}
		stepInputs = append(stepInputs, getStepInputs(convertWorkflowStep(s.StepStatus), inputsSpec, v, valueFromStep))
		for _, sub := range s.SubStepsStatus {
			stepInputs = append(stepInputs, getStepInputs(convertWorkflowStep(sub), inputsSpec, v, valueFromStep))
		}
		if stepName != "" && s.Name == stepName {
			// already found the step
			break
		}
	}
	return apisv1.GetPipelineRunInputResponse{StepInputs: stepInputs}, nil
}

func getWorkflowStepBase(record model.WorkflowRecord, step string) apisv1.StepBase {
	for _, s := range record.Steps {
		if s.Name == step {
			return apisv1.StepBase{
				ID:    s.ID,
				Name:  s.Name,
				Type:  s.Type,
				Phase: string(s.Phase),
			}
		}
	}
	return apisv1.StepBase{}
}

func getLogConfigFromStep(ctxValue map[string]string, step string) (*wfTypes.LogConfig, error) {
	wc := wfContext.WorkflowContext{}
	if err := wc.LoadFromConfigMap(context.TODO(), corev1.ConfigMap{
		Data: ctxValue,
	}); err != nil {
		return nil, err
	}
	config := make(map[string]wfTypes.LogConfig)
	c := wc.GetMutableValue(wfTypes.ContextKeyLogConfig)
	if c == "" {
		return nil, fmt.Errorf("no log config found")
	}

	if err := json.Unmarshal([]byte(c), &config); err != nil {
		return nil, err
	}

	stepConfig, ok := config[step]
	if !ok {
		return nil, fmt.Errorf("no log config found for step %s", step)
	}
	return &stepConfig, nil
}

func getDataFromContext(ctxValue map[string]string) (cue.Value, error) {
	wc := wfContext.WorkflowContext{}
	if err := wc.LoadFromConfigMap(context.TODO(), corev1.ConfigMap{
		Data: ctxValue,
	}); err != nil {
		return cue.Value{}, err
	}
	v, err := wc.GetVar()
	if err != nil {
		return cue.Value{}, err
	}
	if v.Err() != nil {
		return cue.Value{}, v.Err()
	}
	return v, nil
}

func haveSubStep(step model.WorkflowStepStatus, subStep string) (*model.StepStatus, bool) {
	for _, s := range step.SubStepsStatus {
		if s.Name == subStep {
			return &s, true
		}
	}
	return nil, false
}

func convertWorkflowStep(stepStatus model.StepStatus) workflowv1alpha1.StepStatus {
	return workflowv1alpha1.StepStatus{
		Name:    stepStatus.Name,
		ID:      stepStatus.ID,
		Type:    stepStatus.Type,
		Phase:   stepStatus.Phase,
		Message: stepStatus.Message,
		Reason:  stepStatus.Reason,
	}
}

// NewTestWorkflowService create the workflow service instance for testing
func NewTestWorkflowService(ds datastore.DataStore, c client.Client) WorkflowService {
	return &workflowServiceImpl{
		Store: ds, KubeClient: c,
	}
}
