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

package bcode

// ErrWorkflowNotExist application workflow is not exist
var ErrWorkflowNotExist = NewBcode(404, 20002, "application workflow does not exist")

// ErrWorkflowExist application workflow is exist
var ErrWorkflowExist = NewBcode(404, 20003, "application workflow is exist")

// ErrWorkflowNoDefault application default workflow is not exist
var ErrWorkflowNoDefault = NewBcode(404, 20004, "application default workflow does not exist")

// ErrMustQueryByApp you can only query the Workflow list based on applications.
var ErrMustQueryByApp = NewBcode(404, 20005, "you can only query the Workflow list based on applications.")

// ErrWorkflowNoEnv workflow have not env
var ErrWorkflowNoEnv = NewBcode(400, 20006, "workflow must set env name")

// ErrWorkflowRecordNotExist workflow record is not exist
var ErrWorkflowRecordNotExist = NewBcode(404, 20007, "workflow record does not exist")

// ErrWorkflowMode the workflow mode is neither StepByStep nor DAG
var ErrWorkflowMode = NewBcode(400, 20008, "a workflow mode is StepByStep or DAG")

// ErrSharedWorkflowNotFound the shared Workflow is not in the namespaces it is looked for in
var ErrSharedWorkflowNotFound = NewBcode(404, 20009, "the shared workflow is not found")

// ErrSharedWorkflowExists a shared Workflow of that name is already in the scope
var ErrSharedWorkflowExists = NewBcode(400, 20010, "a shared workflow of that name already exists")

// ErrSharedWorkflowInUse a shared Workflow is referenced by a workflow, so it cannot be deleted
var ErrSharedWorkflowInUse = NewBcode(400, 20011, "the shared workflow is used by application workflows")

// ErrSharedWorkflowScope the scope is neither project nor global
var ErrSharedWorkflowScope = NewBcode(400, 20012, "a shared workflow's scope is project or global")

// ErrSharedWorkflowUnreachable a workflow references a shared Workflow its
// environment cannot reach: KubeVela looks in the environment's namespace, then
// the system namespace, so a project's shared Workflow serves only environments
// in the project's namespace.
var ErrSharedWorkflowUnreachable = NewBcode(400, 20013, "the shared workflow is not reachable from this environment")

// ErrWorkflowNotTerminable the workflow has no run that has not finished, so
// there is nothing to terminate
var ErrWorkflowNotTerminable = NewBcode(400, 20014, "the workflow has no unfinished run to terminate")
