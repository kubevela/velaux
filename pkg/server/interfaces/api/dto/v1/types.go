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

package v1

import (
	"encoding/json"
	"time"

	"github.com/kubevela/velaux/pkg/cloudprovider"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/getkin/kin-openapi/openapi3"
	registryv1 "github.com/google/go-containerregistry/pkg/v1"
	wfTypesv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
	workflowv1alpha1 "github.com/kubevela/workflow/api/v1alpha1"
	"helm.sh/helm/v3/pkg/repo"
	corev1 "k8s.io/api/core/v1"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/addon"
	"github.com/oam-dev/kubevela/pkg/config"
	velacommon "github.com/oam-dev/kubevela/pkg/utils/common"
	"github.com/oam-dev/kubevela/pkg/utils/schema"

	pluginTypes "github.com/kubevela/velaux/pkg/plugin/types"
	"github.com/kubevela/velaux/pkg/server/domain/model"
)

var (
	// CtxKeyApplication request context key of application
	CtxKeyApplication = "application"
	// CtxKeyWorkflow request context key of the workflow
	CtxKeyWorkflow = "workflow"
	// CtxKeyWorkflowRecord request context key of the workflow record
	CtxKeyWorkflowRecord = "workflow-record"
	// CtxKeyTarget request context key of workflow
	CtxKeyTarget = "delivery-target"
	// CtxKeyApplicationEnvBinding request context key of env binding
	CtxKeyApplicationEnvBinding = "envbinding-policy"
	// CtxKeyApplicationComponent request context key of component
	CtxKeyApplicationComponent = "component"
	// CtxKeyUser request context key of user
	CtxKeyUser = "user"
	// CtxKeyUserModel request context key of user model
	CtxKeyUserModel = "user-model"
	// CtxKeyProject request context key of project
	CtxKeyProject = "project"
	// CtxKeyToken request context key of request token
	CtxKeyToken = "token"
	// CtxKeyServiceKey request context key of the service key a request came with
	CtxKeyServiceKey = "service-key"
	// CtxKeyPipeline request context key of pipeline
	CtxKeyPipeline = "pipeline"
	// CtxKeyPipelineContext request context key of pipeline context
	CtxKeyPipelineContext = "pipeline-context"
	// CtxKeyPipelineRun request context key of pipeline run
	CtxKeyPipelineRun = "pipeline-run"
)

// AddonPhase defines the phase of an addon
type AddonPhase string

const (
	// AddonPhaseDisabled indicates the addon is disabled
	AddonPhaseDisabled AddonPhase = "disabled"
	// AddonPhaseEnabled indicates the addon is enabled
	AddonPhaseEnabled AddonPhase = "enabled"
	// AddonPhaseEnabling indicates the addon is enabling
	AddonPhaseEnabling AddonPhase = "enabling"
	// AddonPhaseDisabling indicates the addon is enabling
	AddonPhaseDisabling AddonPhase = "disabling"
	// AddonPhaseSuspend indicates the addon is suspend
	AddonPhaseSuspend AddonPhase = "suspend"
)

// EmptyResponse empty response, it will used for delete api
type EmptyResponse struct{}

// NameAlias name and alias
type NameAlias struct {
	Name  string `json:"name"`
	Alias string `json:"alias"`
}

// CreateAddonRegistryRequest defines the format for addon registry create request
type CreateAddonRegistryRequest struct {
	Name   string                   `json:"name" validate:"checkname"`
	Helm   *addon.HelmSource        `json:"helm,omitempty"`
	Git    *addon.GitAddonSource    `json:"git,omitempty" `
	Oss    *addon.OSSAddonSource    `json:"oss,omitempty"`
	Gitee  *addon.GiteeAddonSource  `json:"gitee,omitempty" `
	Gitlab *addon.GitlabAddonSource `json:"gitlab,omitempty" `
}

// UpdateAddonRegistryRequest defines the format for addon registry update request
type UpdateAddonRegistryRequest struct {
	Helm   *addon.HelmSource        `json:"helm,omitempty"`
	Git    *addon.GitAddonSource    `json:"git,omitempty"`
	Oss    *addon.OSSAddonSource    `json:"oss,omitempty"`
	Gitee  *addon.GiteeAddonSource  `json:"gitee,omitempty" `
	Gitlab *addon.GitlabAddonSource `json:"gitlab,omitempty" `
}

// AddonRegistry defines the format for a single addon registry
type AddonRegistry struct {
	Name   string                   `json:"name" validate:"required"`
	Helm   *addon.HelmSource        `json:"helm,omitempty"`
	Git    *addon.GitAddonSource    `json:"git,omitempty"`
	OSS    *addon.OSSAddonSource    `json:"oss,omitempty"`
	Gitee  *addon.GiteeAddonSource  `json:"gitee,omitempty" `
	Gitlab *addon.GitlabAddonSource `json:"gitlab,omitempty" `
}

// ListAddonRegistryResponse list addon registry
type ListAddonRegistryResponse struct {
	Registries []*AddonRegistry `json:"registries"`
}

// EnableAddonRequest defines the format for enable addon request
type EnableAddonRequest struct {
	// Args is the key-value environment variables, e.g. AK/SK credentials.
	Args map[string]interface{} `json:"args,omitempty"`
	// Clusters specify the clusters this addon should be installed, if not specified, it will follow the configure in addon metadata.yaml
	Clusters []string `json:"clusters,omitempty"`
	// Version specify the version of addon to enable
	Version string `json:"version,omitempty"`
	// RegistryName specify the registry name
	RegistryName string `json:"registryName,omitempty"`
	// Acknowledge names the breaking upgrade boundaries the user accepts
	// crossing.
	Acknowledge []string `json:"acknowledge,omitempty"`
}

// ListAddonResponse defines the format for addon list response
type ListAddonResponse struct {
	Addons []*AddonInfo `json:"addons"`

	// Message demonstrate the error info if exists
	Message string `json:"message,omitempty"`
}

// AddonInfo contain addon metaData and some baseInfo
type AddonInfo struct {
	*addon.Meta
	RegistryName string `json:"registryName"`
}

// ListEnabledAddonResponse defines the format for enabled addon list response
type ListEnabledAddonResponse struct {
	EnabledAddons []*AddonBaseStatus `json:"enabledAddons"`
}

// AddonBaseStatus addon base status
type AddonBaseStatus struct {
	Name  string     `json:"name"`
	Phase AddonPhase `json:"phase"`
	// Version is the version installed.
	Version string `json:"version,omitempty"`
	// ManagedBy is the Application whose addon component installed the addon;
	// the addon is enabled, upgraded and disabled there, not here.
	ManagedBy *AddonManager `json:"managedBy,omitempty"`
}

// AddonManager names the Application that manages an addon
type AddonManager struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
}

// DetailAddonResponse defines the format for showing the addon details
type DetailAddonResponse struct {
	addon.Meta

	APISchema *openapi3.Schema `json:"schema"`
	UISchema  schema.UISchema  `json:"uiSchema"`

	// More details about the addon, e.g. README
	Detail            string             `json:"detail,omitempty"`
	Definitions       []*AddonDefinition `json:"definitions"`
	RegistryName      string             `json:"registryName,omitempty"`
	AvailableVersions []string           `json:"availableVersions"`
	// Conditions are what the addon's metadata.cue installs under which
	// scenario, as written; nil for an addon without one.
	Conditions *addon.Conditions `json:"conditions,omitempty"`
}

// AddonPlanStatus is what an enable does with one row of its plan.
type AddonPlanStatus string

const (
	// AddonPlanInstall is installed by the enable.
	AddonPlanInstall AddonPlanStatus = "install"
	// AddonPlanInstalled is an addon dependency already enabled.
	AddonPlanInstalled AddonPlanStatus = "installed"
	// AddonPlanSkip doesn't apply to the values given.
	AddonPlanSkip AddonPlanStatus = "skip"
	// AddonPlanMet is a requirement the cluster meets.
	AddonPlanMet AddonPlanStatus = "met"
	// AddonPlanIncompatible is a requirement the cluster does not meet, which
	// refuses the enable.
	AddonPlanIncompatible AddonPlanStatus = "incompatible"
)

// AddonPlanRow is one requirement, addon, crate, crate line or definition of
// a plan, with what the enable does with it and why.
type AddonPlanRow struct {
	Name   string          `json:"name"`
	Detail string          `json:"detail,omitempty"`
	Status AddonPlanStatus `json:"status"`
	Reason string          `json:"reason,omitempty"`
	// Lines are a crate's API lines.
	Lines []AddonPlanRow `json:"lines,omitempty"`
	// Parameters are the values the addon passes a crate, computed from the
	// values planned with.
	Parameters map[string]interface{} `json:"parameters,omitempty"`
}

// AddonPlanResponse is what enabling an addon with some values would install,
// against this cluster.
type AddonPlanResponse struct {
	// Ready is whether every requirement is met.
	Ready        bool           `json:"ready"`
	Requirements []AddonPlanRow `json:"requirements,omitempty"`
	Addons       []AddonPlanRow `json:"addons,omitempty"`
	Crates       []AddonPlanRow `json:"crates,omitempty"`
	Definitions  []AddonPlanRow `json:"definitions,omitempty"`
	// Error is why the values given cannot be planned, such as a parameter
	// that does not match the addon's schema.
	Error string `json:"error,omitempty"`
	// Upgrade is set when upgrading the enabled addon to this plan crosses
	// breaking boundaries not yet acknowledged.
	Upgrade *AddonUpgradeCheck `json:"upgrade,omitempty"`
}

// AddonUpgradeCheck is what an upgrade asks the user to accept.
type AddonUpgradeCheck struct {
	// From and To are the versions the addon's upgrade rules compare.
	From       string                 `json:"from"`
	To         string                 `json:"to"`
	Boundaries []AddonUpgradeBoundary `json:"boundaries"`
	// Definitions are the definitions the upgrade leaves out that
	// Applications use.
	Definitions []AddonUpgradeDefinition `json:"definitions,omitempty"`
}

// AddonUpgradeBoundary is one breaking boundary an upgrade crosses.
type AddonUpgradeBoundary struct {
	Name    string `json:"name"`
	From    string `json:"from"`
	To      string `json:"to"`
	Message string `json:"message"`
}

// AddonUpgradeDefinition is a definition an upgrade leaves out, with the
// Applications using it as namespace/name.
type AddonUpgradeDefinition struct {
	// Name is the type Applications write.
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	UsedBy []string `json:"usedBy,omitempty"`
}

// AddonDefinition is definition an addon can provide
type AddonDefinition struct {
	// Name is the type Applications write: crate/line/name for a crate-backed
	// definition, the object name for any other.
	Name string `json:"name,omitempty"`
	// can be component/trait...definition
	DefType     string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
}

// AddonStatusResponse defines the format of addon status response
type AddonStatusResponse struct {
	AddonBaseStatus
	Args             map[string]interface{} `json:"args"`
	EnablingProgress *EnablingProgress      `json:"enabling_progress,omitempty"`
	AppStatus        common.AppStatus       `json:"appStatus,omitempty"`
	InstalledVersion string                 `json:"installedVersion,omitempty"`

	// the status of multiple clusters
	Clusters    map[string]map[string]interface{} `json:"clusters,omitempty"`
	AllClusters []NameAlias                       `json:"allClusters,omitempty"`

	// RenderDrift is how the hub has changed since the addon last rendered
	// and what rendering it again would change; nil when nothing has.
	RenderDrift *addon.RenderDrift `json:"renderDrift,omitempty"`
	// RenderDriftError says why the drift could not be checked.
	RenderDriftError string `json:"renderDriftError,omitempty"`
}

// EnablingProgress defines the progress of enabling an addon
type EnablingProgress struct {
	EnabledComponents int `json:"enabled_components"`
	TotalComponents   int `json:"total_components"`
}

// AddonArgsResponse defines the response of addon args
type AddonArgsResponse struct {
	Args map[string]string `json:"args"`
}

// CreateConfigRequest is the request body to creates a config
type CreateConfigRequest struct {
	Name        string         `json:"name" validate:"checkname"`
	Alias       string         `json:"alias"`
	Description string         `json:"description"`
	Template    NamespacedName `json:"template"`
	Properties  string         `json:"properties,omitempty"`
	// PropertiesFrom reads the properties from a Secret in the config's namespace
	// instead; it is used in place of Properties, never with it.
	PropertiesFrom *PropertiesFrom `json:"propertiesFrom,omitempty"`
}

// PropertiesFrom names the Secret key holding a config's properties, as a JSON object.
type PropertiesFrom struct {
	SecretRef SecretKeyRef `json:"secretRef"`
}

// SecretKeyRef is a key of a Secret in the config's namespace; the key defaults
// to properties.
type SecretKeyRef struct {
	Name string `json:"name"`
	Key  string `json:"key,omitempty"`
}

// UpdateConfigRequest is the request body to update a config
type UpdateConfigRequest struct {
	Alias          string          `json:"alias"`
	Description    string          `json:"description"`
	Properties     string          `json:"properties,omitempty"`
	PropertiesFrom *PropertiesFrom `json:"propertiesFrom,omitempty"`
}

// ConfigTemplate define the format for listing configuration types
type ConfigTemplate struct {
	Alias       string    `json:"alias"`
	Name        string    `json:"name"`
	Namespace   string    `json:"namespace"`
	Description string    `json:"description"`
	Scope       string    `json:"scope"`
	Sensitive   bool      `json:"sensitive"`
	CreateTime  time.Time `json:"createTime"`
	// Legacy marks a template kept as a config-template ConfigMap rather than a
	// ConfigTemplate.
	Legacy bool `json:"legacy,omitempty"`
}

// ConfigTemplateDetail define the format for detail the config template
type ConfigTemplateDetail struct {
	ConfigTemplate
	APISchema *openapi3.Schema `json:"schema"`
	UISchema  schema.UISchema  `json:"uiSchema"`
	// OutputSchema is a source definition's `schema`: the value an
	// Application reads with $(source.<name>).
	OutputSchema *openapi3.Schema `json:"outputSchema,omitempty"`
}

// AddonConfigTemplate is a system Config template an addon version ships, as its
// registry serves it, so its credentials can be made before the addon is enabled.
type AddonConfigTemplate struct {
	ConfigTemplate
	// Installed means a template of that name is on the cluster, and the
	// Configs API serves it instead.
	Installed bool            `json:"installed"`
	UISchema  schema.UISchema `json:"uiSchema"`
}

// CreateAddonCredentialRequest writes the Secret an addon's Config template
// renders, into vela-system, before the addon is enabled.
type CreateAddonCredentialRequest struct {
	Registry    string                 `json:"registry"`
	Version     string                 `json:"version"`
	Template    string                 `json:"template" validate:"required"`
	Name        string                 `json:"name" validate:"checkname"`
	Alias       string                 `json:"alias"`
	Description string                 `json:"description"`
	Properties  map[string]interface{} `json:"properties"`
}

// AddonCredential is the Secret an addon credential was written to.
type AddonCredential struct {
	// Secret is the namespace and name, as vela-system/<name>.
	Secret string `json:"secret"`
	// Keys are the Secret's keys the template wrote.
	Keys []string `json:"keys"`
}

// Config define the metadata of a config
type Config struct {
	Template    config.NamespacedName  `json:"template"`
	Name        string                 `json:"name"`
	Namespace   string                 `json:"namespace"`
	Sensitive   bool                   `json:"sensitive"`
	Project     string                 `json:"project"`
	Alias       string                 `json:"alias"`
	Description string                 `json:"description"`
	CreatedTime *time.Time             `json:"createdTime"`
	Properties  map[string]interface{} `json:"properties,omitempty"`
	// PropertiesFrom names the Secret key a config reads its properties from.
	PropertiesFrom *PropertiesFrom               `json:"propertiesFrom,omitempty"`
	Shared         bool                          `json:"shared"`
	Secret         *corev1.Secret                `json:"-"`
	Targets        []*config.ClusterTargetStatus `json:"targets"`
	// Legacy marks a config kept as a Secret VelaUX writes rather than a Config
	// the controller renders.
	Legacy bool `json:"legacy,omitempty"`
	// Phase and Message are a Config's status: Available once rendered, or the
	// reason it could not be.
	Phase   string `json:"phase,omitempty"`
	Message string `json:"message,omitempty"`
}

// ListConfigResponse is the response body for listing the configs
type ListConfigResponse struct {
	Configs []*Config `json:"configs"`
}

// SecretSummary names a Secret a config's properties may come from: its type and
// keys, never what they hold.
type SecretSummary struct {
	Name string   `json:"name"`
	Type string   `json:"type"`
	Keys []string `json:"keys"`
}

// ListSecretsResponse lists the Secrets where a config is made.
type ListSecretsResponse struct {
	Secrets []*SecretSummary `json:"secrets"`
}

// ListConfigTemplateResponse is the response body for listing the config templates
type ListConfigTemplateResponse struct {
	Templates []*ConfigTemplate `json:"templates"`
}

// ImageResponse is the response for checking image
type ImageResponse struct {
	Existed bool   `json:"existed"`
	Secret  string `json:"secret"`
}

// AccessKeyRequest request parameters to access cloud provider
type AccessKeyRequest struct {
	AccessKeyID     string `json:"accessKeyID"`
	AccessKeySecret string `json:"accessKeySecret"`
}

// CreateClusterRequest request parameters to create a cluster
type CreateClusterRequest struct {
	Name             string            `json:"name" validate:"checkname"`
	Alias            string            `json:"alias" validate:"checkalias" optional:"true"`
	Description      string            `json:"description,omitempty"`
	Icon             string            `json:"icon"`
	KubeConfig       string            `json:"kubeConfig,omitempty" validate:"required_without=KubeConfigSecret"`
	KubeConfigSecret string            `json:"kubeConfigSecret,omitempty" validate:"required_without=KubeConfig"`
	Labels           map[string]string `json:"labels,omitempty"`
	DashboardURL     string            `json:"dashboardURL,omitempty"`
}

// ConnectCloudClusterRequest request parameters to create a cluster from cloud cluster
type ConnectCloudClusterRequest struct {
	AccessKeyID     string            `json:"accessKeyID"`
	AccessKeySecret string            `json:"accessKeySecret"`
	ClusterID       string            `json:"clusterID"`
	Name            string            `json:"name" validate:"checkname"`
	Alias           string            `json:"alias" optional:"true" validate:"checkalias"`
	Description     string            `json:"description,omitempty" optional:"true"`
	Icon            string            `json:"icon"`
	Labels          map[string]string `json:"labels,omitempty"`
}

// CreateCloudClusterRequest request parameters to create a cloud cluster (buy one)
type CreateCloudClusterRequest struct {
	AccessKeyID       string `json:"accessKeyID"`
	AccessKeySecret   string `json:"accessKeySecret"`
	Name              string `json:"name" validate:"checkname"`
	Zone              string `json:"zone"`
	WorkerNumber      int    `json:"workerNumber"`
	CPUCoresPerWorker int64  `json:"cpuCoresPerWorker"`
	MemoryPerWorker   int64  `json:"memoryPerWorker"`
}

// ClusterResourceInfo resource info of cluster
type ClusterResourceInfo struct {
	WorkerNumber     int      `json:"workerNumber"`
	MasterNumber     int      `json:"masterNumber"`
	MemoryCapacity   int64    `json:"memoryCapacity"`
	CPUCapacity      int64    `json:"cpuCapacity"`
	GPUCapacity      int64    `json:"gpuCapacity,omitempty"`
	PodCapacity      int64    `json:"podCapacity"`
	MemoryUsed       int64    `json:"memoryUsed"`
	CPUUsed          int64    `json:"cpuUsed"`
	GPUUsed          int64    `json:"gpuUsed,omitempty"`
	PodUsed          int64    `json:"podUsed"`
	StorageClassList []string `json:"storageClassList,omitempty"`
}

// CreateClusterNamespaceRequest request parameter to create namespace in cluster
type CreateClusterNamespaceRequest struct {
	Namespace string `json:"namespace"`
}

// CreateClusterNamespaceResponse response parameter for created namespace in cluster
type CreateClusterNamespaceResponse struct {
	Exists bool `json:"exists"`
}

// DetailClusterResponse cluster detail information model
type DetailClusterResponse struct {
	model.Cluster
	ResourceInfo ClusterResourceInfo `json:"resourceInfo"`
}

// ListClusterResponse list cluster
type ListClusterResponse struct {
	Clusters []ClusterBase `json:"clusters"`
	Total    int64         `json:"total"`
}

// ListCloudClusterResponse list cloud clusters
type ListCloudClusterResponse struct {
	Clusters []cloudprovider.CloudCluster `json:"clusters"`
	Total    int                          `json:"total"`
}

// CreateCloudClusterResponse return values for cloud cluster create request
type CreateCloudClusterResponse struct {
	Name      string `json:"clusterName"`
	ClusterID string `json:"clusterID"`
	Status    string `json:"status"`
}

// ListCloudClusterCreationResponse return the cluster names of creation process of cloud clusters
type ListCloudClusterCreationResponse struct {
	Creations []CreateCloudClusterResponse `json:"creations"`
}

// ClusterBase cluster base model
type ClusterBase struct {
	Name        string            `json:"name"`
	Alias       string            `json:"alias" optional:"true" validate:"checkalias"`
	Description string            `json:"description" optional:"true"`
	Icon        string            `json:"icon" optional:"true"`
	Labels      map[string]string `json:"labels" optional:"true"`

	Provider     model.ProviderInfo `json:"providerInfo"`
	APIServerURL string             `json:"apiServerURL"`
	DashboardURL string             `json:"dashboardURL"`

	Status string `json:"status"`
	Reason string `json:"reason"`
}

// ListApplicationOptions list application  query options
type ListApplicationOptions struct {
	Projects   []string          `json:"projects"`
	Env        string            `json:"env"`
	TargetName string            `json:"targetName"`
	Query      string            `json:"query"`
	Labels     map[string]string `json:"labels"`
	// WithStatus fills each application's status summary from its envs.
	WithStatus bool `json:"withStatus"`
	// Addons is exclude, to leave out the applications addons install, or only,
	// for those alone; every application otherwise.
	Addons string `json:"addons,omitempty"`
}

// ListApplicationResponse list applications by query params
type ListApplicationResponse struct {
	Applications []*ApplicationBase `json:"applications"`
}

// EnvBindingList env binding list
type EnvBindingList []*EnvBinding

// ApplicationBase application base model
type ApplicationBase struct {
	Name        string            `json:"name"`
	Alias       string            `json:"alias"`
	Project     *ProjectBase      `json:"project"`
	Description string            `json:"description"`
	CreateTime  time.Time         `json:"createTime"`
	UpdateTime  time.Time         `json:"updateTime"`
	Icon        string            `json:"icon"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
	ReadOnly    bool              `json:"readOnly,omitempty"`
	// Status summarises the application across its envs, when listed with status.
	Status *ApplicationStatusSummary `json:"status,omitempty"`
}

// The health of an application, worst first.
const (
	AppHealthFailed      = "failed"
	AppHealthUnhealthy   = "unhealthy"
	AppHealthSuspended   = "suspended"
	AppHealthProgressing = "progressing"
	AppHealthHealthy     = "healthy"
	AppHealthUndeployed  = "undeployed"
)

// ApplicationStatusSummary is an application's health at a glance: the worst
// of its envs, and its components counted across them.
type ApplicationStatusSummary struct {
	Health string `json:"health"`
	// Workflow is the workflow phase of the env setting the health.
	Workflow string `json:"workflow,omitempty"`
	// Components counts each component once per place it runs.
	Components        int                 `json:"components"`
	HealthyComponents int                 `json:"healthyComponents"`
	Envs              []*EnvStatusSummary `json:"envs,omitempty"`
}

// EnvStatusSummary is an application's health in one env.
type EnvStatusSummary struct {
	Env               string `json:"env"`
	Health            string `json:"health"`
	Phase             string `json:"phase"`
	Workflow          string `json:"workflow,omitempty"`
	Components        int    `json:"components"`
	HealthyComponents int    `json:"healthyComponents"`
}

// AppCompareResponse application compare result
type AppCompareResponse struct {
	IsDiff bool `json:"isDiff"`
	// Error says why the two could not be compared; IsDiff is then false
	// because nothing is known, not because nothing differs.
	Error         string `json:"error,omitempty"`
	DiffReport    string `json:"diffReport"`
	BaseAppYAML   string `json:"baseAppYAML"`
	TargetAppYAML string `json:"targetAppYAML"`
}

// AppResetResponse application reset result
type AppResetResponse struct {
	IsReset bool `json:"isReset"`
}

// AppCompareReq  application compare req
type AppCompareReq struct {
	CompareRevisionWithRunning *CompareRevisionWithRunningOption `json:"compareRevisionWithRunning,omitempty"`
	CompareRevisionWithLatest  *CompareRevisionWithLatestOption  `json:"compareRevisionWithLatest,omitempty"`
	CompareLatestWithRunning   *CompareLatestWithRunningOption   `json:"compareLatestWithRunning,omitempty"`
}

// CompareRevisionWithRunningOption means compare the specified version with the application in cluster.
type CompareRevisionWithRunningOption struct {
	// Revision, If not specified, means use the latest revision.
	Revision string `json:"revision" optional:"true"`
}

// CompareRevisionWithLatestOption means compare the the specified version with the latest application configuration
type CompareRevisionWithLatestOption struct {
	// Revision, If not specified, means use the latest revision.
	Revision string `json:"revision" optional:"true"`
}

// CompareLatestWithRunningOption means compare the latest configuration with the app in cluster.
type CompareLatestWithRunningOption struct {
	Env string `json:"env" validate:"required"`
}

// AppDryRunReq application dry-run req
type AppDryRunReq struct {
	DryRunType string `json:"dryRunType" validate:"oneof=APP REVISION"`
	Env        string `json:"env"`
	Workflow   string `json:"workflow"`
	Version    string `json:"version"`
}

// AppDryRunResponse application dry-run result
type AppDryRunResponse struct {
	YAML    string `json:"yaml"`
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

// ApplicationStatusResponse application env status response body
type ApplicationStatusResponse struct {
	EnvName string             `json:"envName"`
	Status  *ApplicationStatus `json:"status"`
}

// ApplicationStatus is an Application's status as KubeVela reports it. Fields
// the KubeVela types VelaUX builds against do not carry yet sit beside them.
type ApplicationStatus struct {
	common.AppStatus `json:",inline"`
	// Dependencies is what each component depends on: the components named in
	// its dependsOn, those whose outputs its inputs read, and those its property
	// expressions read.
	Dependencies []ComponentDependency `json:"dependencies,omitempty"`
	// Paused is whether the controller skips the Application: it carries the
	// controller.core.oam.dev/pause label.
	Paused bool `json:"paused,omitempty"`
	// ReconcileInterval is the Application's own resync period, where it sets one.
	ReconcileInterval string `json:"reconcileInterval,omitempty"`
	// RestartWorkflow is a pending or recurring workflow restart: "true", a time
	// or an interval. status.workflowRestartScheduledAt is when it next runs.
	RestartWorkflow string `json:"restartWorkflow,omitempty"`
	// AutoUpdate is whether the Application follows definition changes. KubeVela
	// refuses it beside the publishVersion every VelaUX deploy sets.
	AutoUpdate bool `json:"autoUpdate,omitempty"`
	// ChangedOutsideVelaUX is whether the spec changed after VelaUX last deployed it. KubeVela doesn't roll such a
	// change out while the publishVersion of that deploy stays.
	ChangedOutsideVelaUX bool `json:"changedOutsideVelaux,omitempty"`
	// Redirects are the types the Application names that KubeVela renders with
	// the definition replacing them, from its Redirected condition.
	Redirects []TypeRedirect `json:"redirects,omitempty"`
}

// TypeRedirect is a type an Application names that KubeVela redirected to the
// definition declaring it replaces it.
type TypeRedirect struct {
	// Kind is the kind of definition, such as ComponentDefinition.
	Kind string `json:"kind"`
	// Type is the type as the Application writes it.
	Type string `json:"type"`
	// RedirectedTo is the replacing definition as Applications name it.
	RedirectedTo string `json:"redirectedTo"`
	// Denied is set when the Application's user may not get the replacing
	// definition, so the type does not render.
	Denied bool `json:"denied,omitempty"`
}

// AppliedResource is an object an env's Application applied, and the cluster
// it is on: local for the hub.
type AppliedResource struct {
	Cluster    string `json:"cluster"`
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
}

// ListAppliedResourcesResponse is what an env's Application applied.
type ListAppliedResourcesResponse struct {
	Resources []AppliedResource `json:"resources"`
}

// ListApplicationTraitsResponse is a component's traits.
type ListApplicationTraitsResponse struct {
	Traits []*ApplicationTrait `json:"traits"`
}

// ReconcileIntervalRequest sets an Application's resync period; empty clears it.
type ReconcileIntervalRequest struct {
	Interval string `json:"interval"`
}

// RestartWorkflowRequest restarts an Application's workflow: now when empty, at
// an RFC3339 time, or after every completion when an interval.
type RestartWorkflowRequest struct {
	Schedule string `json:"schedule"`
}

// ComponentDependency is one component another depends on, as the
// Application's status.dependencies reports it. Source is where it is declared:
// dependsOn, inputs or expression. Cluster and Namespace are set when an
// expression reads the component at a placement it names.
type ComponentDependency struct {
	Component string `json:"component"`
	DependsOn string `json:"dependsOn"`
	Source    string `json:"source"`
	Cluster   string `json:"cluster,omitempty"`
	Namespace string `json:"namespace,omitempty"`
}

// ApplicationStatusListResponse the all env status of an application
type ApplicationStatusListResponse struct {
	Status []*ApplicationStatusResponse `json:"status"`
}

// ApplicationStatisticsResponse application statistics response body
type ApplicationStatisticsResponse struct {
	EnvCount      int64 `json:"envCount"`
	TargetCount   int64 `json:"targetCount"`
	RevisionCount int64 `json:"revisionCount"`
	WorkflowCount int64 `json:"workflowCount"`
}

// CreateApplicationRequest create application request body
type CreateApplicationRequest struct {
	Name        string            `json:"name" validate:"checkname"`
	Alias       string            `json:"alias" validate:"checkalias" optional:"true"`
	Project     string            `json:"project" validate:"checkname"`
	Description string            `json:"description" optional:"true"`
	Icon        string            `json:"icon"`
	Labels      map[string]string `json:"labels,omitempty"`
	// Annotations are set on the application as created, such as
	// app.oam.dev/cel-expressions to have it read $( ) expressions.
	Annotations map[string]string       `json:"annotations,omitempty"`
	EnvBinding  []*EnvBinding           `json:"envBinding,omitempty"`
	Component   *CreateComponentRequest `json:"component"`
	// WorkflowMode is StepByStep or DAG for the workflows created for EnvBinding;
	// KubeVela's default when empty.
	WorkflowMode string `json:"workflowMode,omitempty"`
}

// UpdateApplicationRequest update application base config
type UpdateApplicationRequest struct {
	Alias       string            `json:"alias" validate:"checkalias" optional:"true"`
	Description string            `json:"description" optional:"true"`
	Icon        string            `json:"icon" optional:"true"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

// CreateApplicationTriggerRequest create application trigger
type CreateApplicationTriggerRequest struct {
	Name          string `json:"name" validate:"checkname"`
	Alias         string `json:"alias" validate:"checkalias" optional:"true"`
	Description   string `json:"description" optional:"true"`
	WorkflowName  string `json:"workflowName"`
	Type          string `json:"type" validate:"oneof=webhook"`
	PayloadType   string `json:"payloadType" validate:"checkpayloadtype"`
	ComponentName string `json:"componentName,omitempty" optional:"true"`
	Registry      string `json:"registry,omitempty" optional:"true"`
}

// UpdateApplicationTriggerRequest update application trigger
type UpdateApplicationTriggerRequest struct {
	Alias         string `json:"alias" validate:"checkalias" optional:"true"`
	Description   string `json:"description" optional:"true"`
	WorkflowName  string `json:"workflowName"`
	PayloadType   string `json:"payloadType" validate:"checkpayloadtype"`
	ComponentName string `json:"componentName,omitempty" optional:"true"`
	Registry      string `json:"registry,omitempty" optional:"true"`
}

// ApplicationTriggerBase application trigger base model
type ApplicationTriggerBase struct {
	Name          string    `json:"name"`
	Alias         string    `json:"alias,omitempty"`
	Description   string    `json:"description,omitempty"`
	WorkflowName  string    `json:"workflowName"`
	Type          string    `json:"type"`
	PayloadType   string    `json:"payloadType"`
	Token         string    `json:"token"`
	ComponentName string    `json:"componentName,omitempty"`
	Registry      string    `json:"registry"`
	CreateTime    time.Time `json:"createTime"`
	UpdateTime    time.Time `json:"updateTime"`
}

// ListApplicationTriggerResponse list application triggers response body
type ListApplicationTriggerResponse struct {
	Triggers []*ApplicationTriggerBase `json:"triggers"`
}

// HandleApplicationTriggerWebhookRequest handles application trigger webhook request
type HandleApplicationTriggerWebhookRequest struct {
	Action   string                       `json:"action,omitempty"`
	Step     string                       `json:"step,omitempty"`
	Upgrade  map[string]*model.JSONStruct `json:"upgrade,omitempty"`
	CodeInfo *model.CodeInfo              `json:"codeInfo,omitempty"`
}

// HandleApplicationTriggerACRRequest handles application trigger ACR request
type HandleApplicationTriggerACRRequest struct {
	PushData   ACRPushData   `json:"push_data"`
	Repository ACRRepository `json:"repository"`
}

// ACRPushData is the push data of ACR
type ACRPushData struct {
	Digest   string `json:"digest"`
	PushedAt string `json:"pushed_at"`
	Tag      string `json:"tag"`
}

// ACRRepository is the repository of ACR
type ACRRepository struct {
	DateCreated            string `json:"date_created"`
	Name                   string `json:"name"`
	Namespace              string `json:"namespace"`
	Region                 string `json:"region"`
	RepoAuthenticationType string `json:"repo_authentication_type"`
	RepoFullName           string `json:"repo_full_name"`
	RepoOriginType         string `json:"repo_origin_type"`
	RepoType               string `json:"repo_type"`
}

// HandleApplicationHarborReq handles application trigger harbor request
type HandleApplicationHarborReq struct {
	Type      string    `json:"type"`
	OccurAt   int64     `json:"occur_at"`
	Operator  string    `json:"operator"`
	EventData EventData `json:"event_data"`
}

// Resources is the image info of harbor
type Resources struct {
	Digest      string `json:"digest"`
	Tag         string `json:"tag"`
	ResourceURL string `json:"resource_url"`
}

// Repository is the repository of harbor
type Repository struct {
	DateCreated  int64  `json:"date_created"`
	Name         string `json:"name"`
	Namespace    string `json:"namespace"`
	RepoFullName string `json:"repo_full_name"`
	RepoType     string `json:"repo_type"`
}

// EventData is the event info of harbor
type EventData struct {
	Resources  []Resources `json:"resources"`
	Repository Repository  `json:"repository"`
}

// HandleApplicationTriggerDockerHubRequest application trigger DockerHub webhook request
type HandleApplicationTriggerDockerHubRequest struct {
	CallbackURL string              `json:"callback_url"`
	PushData    DockerHubData       `json:"push_data"`
	Repository  DockerHubRepository `json:"repository"`
}

// DockerHubData is the push data of dockerhub
type DockerHubData struct {
	Images   []string `json:"images"`
	PushedAt int64    `json:"pushed_at"`
	Pusher   string   `json:"pusher"`
	Tag      string   `json:"tag"`
}

// DockerHubRepository is the repository of dockerhub
type DockerHubRepository struct {
	CommentCount    int    `json:"comment_count"`
	DateCreated     int64  `json:"date_created"`
	Description     string `json:"description"`
	Dockerfile      string `json:"dockerfile"`
	FullDescription string `json:"full_description"`
	IsOfficial      bool   `json:"is_official"`
	IsPrivate       bool   `json:"is_private"`
	IsTrusted       bool   `json:"is_trusted"`
	Name            string `json:"name"`
	Namespace       string `json:"namespace"`
	Owner           string `json:"owner"`
	RepoName        string `json:"repo_name"`
	RepoURL         string `json:"repo_url"`
	StartCount      int    `json:"star_count"`
	Status          string `json:"status"`
}

// HandleApplicationTriggerJFrogRequest application trigger JFrog webhook request
type HandleApplicationTriggerJFrogRequest struct {
	Domain    string           `json:"domain"`
	EventType string           `json:"event_type"`
	Data      JFrogWebhookData `json:"data"`
}

// JFrogWebhookData is the data of JFrog webhook request
type JFrogWebhookData struct {
	URL       string `json:"url"`
	ImageName string `json:"image_name"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	RepoKey   string `json:"repo_key"`
	Digest    string `json:"sha256"`
	Tag       string `json:"tag"`
}

// EnvBinding application env binding
type EnvBinding struct {
	Name string `json:"name" validate:"checkname"`
	// TODO: support componentsPatch
}

// EnvBindingTarget the target struct in the envbinding base struct
type EnvBindingTarget struct {
	NameAlias
	Cluster *ClusterTarget `json:"cluster,omitempty"`
}

// EnvBindingBase application env binding
type EnvBindingBase struct {
	Name               string             `json:"name" validate:"checkname"`
	Alias              string             `json:"alias" validate:"checkalias" optional:"true"`
	Description        string             `json:"description,omitempty" optional:"true"`
	TargetNames        []string           `json:"targetNames"`
	Targets            []EnvBindingTarget `json:"targets,omitempty"`
	ComponentSelector  *ComponentSelector `json:"componentSelector" optional:"true"`
	CreateTime         time.Time          `json:"createTime"`
	UpdateTime         time.Time          `json:"updateTime"`
	AppDeployName      string             `json:"appDeployName"`
	AppDeployNamespace string             `json:"appDeployNamespace"`
	Workflow           NameAlias          `json:"workflow"`
}

// DetailEnvBindingResponse defines the response of env-binding details
type DetailEnvBindingResponse struct {
	EnvBindingBase
}

// ClusterSelector cluster selector
type ClusterSelector struct {
	Name string `json:"name" validate:"checkname"`
	// Adapt to a scenario where only one Namespace is available or a user-defined Namespace is available.
	Namespace string `json:"namespace,omitempty"`
}

// ComponentSelector component selector
type ComponentSelector struct {
	Components []string `json:"components"`
}

// DetailApplicationResponse application  detail
type DetailApplicationResponse struct {
	ApplicationBase
	Policies     []string                `json:"policies"`
	EnvBindings  []string                `json:"envBindings"`
	ResourceInfo ApplicationResourceInfo `json:"resourceInfo"`
}

// ApplicationResourceInfo application-level resource consumption statistics
type ApplicationResourceInfo struct {
	ComponentNum int64 `json:"componentNum"`
	// Others, such as: Memory、CPU、GPU、Storage
}

// ComponentBase component  base model
type ComponentBase struct {
	Name        string            `json:"name"`
	Alias       string            `json:"alias"`
	Description string            `json:"description"`
	Labels      map[string]string `json:"labels,omitempty"`
	// Type is the component's type, named as a component's detail names it.
	Type string `json:"type"`
	// ComponentType is the component's type.
	//
	// Deprecated: use Type.
	ComponentType string                        `json:"componentType"`
	Main          bool                          `json:"main"`
	Icon          string                        `json:"icon,omitempty"`
	DependsOn     []string                      `json:"dependsOn"`
	Creator       string                        `json:"creator,omitempty"`
	CreateTime    time.Time                     `json:"createTime"`
	UpdateTime    time.Time                     `json:"updateTime"`
	Inputs        wfTypesv1alpha1.StepInputs    `json:"inputs,omitempty"`
	Outputs       wfTypesv1alpha1.StepOutputs   `json:"outputs,omitempty"`
	Traits        []*ApplicationTrait           `json:"traits"`
	WorkloadType  common.WorkloadTypeDescriptor `json:"workloadType,omitempty"`
}

// ComponentListResponse list component
type ComponentListResponse struct {
	Components []*ComponentBase `json:"components"`
}

// CreateComponentRequest create component  request model
type CreateComponentRequest struct {
	Name          string                           `json:"name" validate:"checkname"`
	Alias         string                           `json:"alias" validate:"checkalias" optional:"true"`
	Description   string                           `json:"description" optional:"true"`
	Icon          string                           `json:"icon" optional:"true"`
	Labels        map[string]string                `json:"labels,omitempty"`
	ComponentType string                           `json:"componentType" validate:"checktype"`
	Properties    string                           `json:"properties,omitempty"`
	DependsOn     []string                         `json:"dependsOn" optional:"true"`
	Inputs        wfTypesv1alpha1.StepInputs       `json:"inputs,omitempty" optional:"true"`
	Outputs       wfTypesv1alpha1.StepOutputs      `json:"outputs,omitempty" optional:"true"`
	Traits        []*CreateApplicationTraitRequest `json:"traits,omitempty" optional:"true"`
}

// UpdateApplicationComponentRequest update component request body
type UpdateApplicationComponentRequest struct {
	Alias       *string            `json:"alias" optional:"true"`
	Description *string            `json:"description" optional:"true"`
	Icon        *string            `json:"icon" optional:"true"`
	Labels      *map[string]string `json:"labels,omitempty"`
	Properties  *string            `json:"properties,omitempty"`
	DependsOn   *[]string          `json:"dependsOn" optional:"true"`
	// UseType renames the component's type, as Use on a redirected type does:
	// the properties stay as written.
	UseType *string `json:"useType,omitempty" optional:"true"`
}

// DetailComponentResponse detail component response body
type DetailComponentResponse struct {
	model.ApplicationComponent
	Definition v1beta1.ComponentDefinitionSpec `json:"definition"`
}

// ListApplicationComponentOptions list app  component list
type ListApplicationComponentOptions struct {
	EnvName string `json:"envName"`
}

// CreateApplicationTemplateRequest create app template request model
type CreateApplicationTemplateRequest struct {
	TemplateName string `json:"templateName" validate:"checkname"`
	Version      string `json:"version" validate:"required"`
	Description  string `json:"description"`
}

// ApplicationTemplateBase app template model
type ApplicationTemplateBase struct {
	TemplateName string                        `json:"templateName"`
	Versions     []*ApplicationTemplateVersion `json:"versions,omitempty"`
	CreateTime   time.Time                     `json:"createTime"`
	UpdateTime   time.Time                     `json:"updateTime"`
}

// ApplicationTemplateVersion template version model
type ApplicationTemplateVersion struct {
	Version     string    `json:"version"`
	Description string    `json:"description"`
	CreateUser  string    `json:"createUser"`
	CreateTime  time.Time `json:"createTime"`
	UpdateTime  time.Time `json:"updateTime"`
}

// ListProjectResponse list project response body
type ListProjectResponse struct {
	Projects []*ProjectBase `json:"projects"`
	Total    int64          `json:"total"`
}

// ProjectBase project base model
type ProjectBase struct {
	Name        string    `json:"name"`
	Alias       string    `json:"alias"`
	Description string    `json:"description"`
	CreateTime  time.Time `json:"createTime"`
	UpdateTime  time.Time `json:"updateTime"`
	Owner       NameAlias `json:"owner,omitempty"`
	Namespace   string    `json:"namespace"`
}

// CreateProjectRequest create project request body
type CreateProjectRequest struct {
	Name        string `json:"name" validate:"checkname"`
	Alias       string `json:"alias" validate:"checkalias" optional:"true"`
	Description string `json:"description" optional:"true"`
	Owner       string `json:"owner" optional:"true"`
	// the namespace to save the pipelines belong to this project.
	Namespace string `json:"namespace" optional:"true"`
}

// UpdateProjectRequest update a project request body
type UpdateProjectRequest struct {
	Alias       string `json:"alias" validate:"checkalias" optional:"true"`
	Description string `json:"description" optional:"true"`
	Owner       string `json:"owner" optional:"true"`
}

// Env models the data of env in API
type Env struct {
	Name        string `json:"name"`
	Alias       string `json:"alias"`
	Description string `json:"description,omitempty"  optional:"true"`

	// Project defines the project this Env belongs to
	Project NameAlias `json:"project"`
	// Namespace defines the K8s namespace of the Env in control plane
	Namespace string `json:"namespace"`

	// Targets defines the name of delivery target that belongs to this env
	// In one project, a delivery target can only belong to one env.
	Targets []NameAlias `json:"targets,omitempty"  optional:"true"`

	CreateTime time.Time `json:"createTime"`
	UpdateTime time.Time `json:"updateTime"`
}

// ListEnvOptions list envs by query options
type ListEnvOptions struct {
	Project string `json:"project"`
}

// ListEnvResponse response the while env list
type ListEnvResponse struct {
	Envs  []*Env `json:"envs"`
	Total int64  `json:"total"`
}

// CreateEnvRequest contains the env data as request body
type CreateEnvRequest struct {
	Name        string `json:"name" validate:"checkname"`
	Alias       string `json:"alias" validate:"checkalias" optional:"true"`
	Description string `json:"description,omitempty"  optional:"true"`

	// Project defines the project this Env belongs to
	Project string `json:"project"`
	// Namespace defines the K8s namespace of the Env in control plane
	Namespace string `json:"namespace"`

	// Targets defines the name of delivery target that belongs to this env
	// In one project, a delivery target can only belong to one env.
	Targets []string `json:"targets,omitempty"  optional:"true"`

	// AllowTargetConflict means allow binding the targets that belong to other envs
	AllowTargetConflict bool `json:"allowTargetConflict,omitempty"  optional:"true"`
}

// UpdateEnvRequest defines the data of Env for update
type UpdateEnvRequest struct {
	Alias       string `json:"alias" validate:"checkalias" optional:"true"`
	Description string `json:"description,omitempty"  optional:"true"`
	// Targets defines the name of delivery target that belongs to this env
	// In one project, a delivery target can only belong to one env.
	Targets []string `json:"targets,omitempty"  optional:"true"`
}

// ListDefinitionResponse list definition response model
type ListDefinitionResponse struct {
	Definitions []*DefinitionBase `json:"definitions"`
}

// DefinitionRevision is one revision of a definition, as an Application pins it.
type DefinitionRevision struct {
	// Revision is the revision's number, which counts up with every change.
	Revision int64 `json:"revision"`
	// Version is what follows @ in a type pinned to the revision: v2 for a
	// numbered revision, v1.2.0 for one the definition's spec.version names.
	Version    string    `json:"version"`
	Hash       string    `json:"hash"`
	CreateTime time.Time `json:"createTime"`
}

// ListDefinitionRevisionsResponse is a definition's revisions, newest first.
type ListDefinitionRevisionsResponse struct {
	Revisions []DefinitionRevision `json:"revisions"`
}

// DetailDefinitionResponse get definition detail
type DetailDefinitionResponse struct {
	DefinitionBase
	APISchema *openapi3.Schema `json:"schema"`
	UISchema  schema.UISchema  `json:"uiSchema"`
	// OutputSchema is a source definition's `schema`: the value an
	// Application reads with $(source.<name>).
	OutputSchema *openapi3.Schema `json:"outputSchema,omitempty"`
	// RedirectedFrom is the type asked for when no definition is named for it
	// and this definition, which declares it replaces that type, was found
	// instead, as KubeVela renders an Application naming it.
	RedirectedFrom string `json:"redirectedFrom,omitempty"`
}

// UpdateUISchemaRequest the request body struct about updated ui schema
type UpdateUISchemaRequest struct {
	DefinitionType string          `json:"type"`
	UISchema       schema.UISchema `json:"uiSchema"`
}

// UpdateDefinitionStatusRequest the request body struct about updated definition
// Only support set the status of definition
type UpdateDefinitionStatusRequest struct {
	DefinitionType string `json:"type"`
	HiddenInUI     bool   `json:"hiddenInUI"`
}

// DefinitionBase is the definition base model
type DefinitionBase struct {
	// Name is the definition object's name, which the definition routes take.
	Name string `json:"name"`
	// Type is how an Application names the definition: its name, or crate/line/name
	// for a crate's.
	Type string `json:"type"`
	// Namespace is where the definition is; Scope says whether that is its
	// project's ("project") or the system namespace ("global").
	Namespace string `json:"namespace,omitempty"`
	Scope     string `json:"scope,omitempty"`
	// Overridden marks a global definition the project has one of its own name
	// for, which KubeVela runs in the project's namespace in its place.
	Overridden  bool              `json:"overridden,omitempty"`
	Alias       string            `json:"alias"`
	Description string            `json:"description"`
	Icon        string            `json:"icon"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Category    string            `json:"category"`
	// RequiresAddon names the addon the definition only works with, from its
	// custom.definition.oam.dev/ui-requires-addon annotation.
	RequiresAddon string `json:"requiresAddon,omitempty"`
	// WorkloadType the component workload type
	//
	// Deprecated: it same as component.workload.type
	WorkloadType string `json:"workloadType,omitempty"`
	// OwnerAddon indicates which addon created this definition
	OwnerAddon   string                              `json:"ownerAddon"`
	Trait        *v1beta1.TraitDefinitionSpec        `json:"trait,omitempty"`
	Component    *v1beta1.ComponentDefinitionSpec    `json:"component,omitempty"`
	Policy       *v1beta1.PolicyDefinitionSpec       `json:"policy,omitempty"`
	WorkflowStep *v1beta1.WorkflowStepDefinitionSpec `json:"workflowStep,omitempty"`
	Source       *v1beta1.SourceDefinitionSpec       `json:"source,omitempty"`
	// PolicyScope is how KubeVela applies a policy: Builtin, consumed by
	// KubeVela itself; Workload, rendered with the Application's components; or
	// Application, applied to the Application as a whole before it renders.
	PolicyScope string `json:"policyScope,omitempty"`
	// Restrictions are the namespaces that may use the definition and its quota,
	// as the Application webhook enforces them: spec.restrictions combined with
	// the restrict-namespaces annotation. Absent means unrestricted.
	Restrictions *common.DefinitionRestrictions `json:"restrictions,omitempty"`
	// UnusableIn are the namespaces asked about whose Applications the
	// restrictions keep from using the definition.
	UnusableIn []string `json:"unusableIn,omitempty"`
	// Abstract marks a definition that may only be extended, never used by an
	// Application directly.
	Abstract bool `json:"abstract,omitempty"`
	// Extends names the definition this one is built on.
	Extends string `json:"extends,omitempty"`
	// Replaces are the types the definition declares it replaces: an
	// Application naming one, where no definition has that name, renders this
	// one instead.
	Replaces []string `json:"replaces,omitempty"`
	// Deprecated marks a definition labelled deprecated, or left out by an
	// addon upgrade. Unless DeprecatedPermitted, a new use of it is refused, so
	// it is listed only for those asking for every definition.
	Deprecated bool `json:"deprecated,omitempty"`
	// DeprecatedPermitted admits a new use of a deprecated definition, with a
	// warning.
	DeprecatedPermitted bool `json:"deprecatedPermitted,omitempty"`
	// DeprecatedBy is what left it out, as a person reads it: "addon fluxcd@4.0.0" or "crate kit@1.0.0".
	DeprecatedBy string `json:"deprecatedBy,omitempty"`
	// Retired marks a definition no new use may name, and whose existing
	// Applications stop reconciling.
	Retired bool `json:"retired,omitempty"`
	// CurrentLine marks the highest ranking stable line of a crate's definition
	// installed in more than one line.
	CurrentLine bool `json:"currentLine,omitempty"`
}

// DefinitionUsageResponse is how much each namespace uses a definition, against
// the quota that governs it.
type DefinitionUsageResponse struct {
	Usage []NamespaceUsage `json:"usage"`
}

// Usage states: how a namespace's use of a definition compares with its quota.
const (
	// UsageStateOK is use below the level the quota flags.
	UsageStateOK = "ok"
	// UsageStateWarn is use at or above the quota's warn level.
	UsageStateWarn = "warn"
	// UsageStateOver is use beyond the quota's limit; the next Application to add
	// to it is refused.
	UsageStateOver = "over"
	// UsageStateExempt is a namespace annotated to skip every quota.
	UsageStateExempt = "exempt"
	// UsageStateUnlimited is a namespace no quota entry governs.
	UsageStateUnlimited = "unlimited"
)

// NamespaceUsage is one namespace's use of a definition, counted as the
// Application webhook counts it, with the quota entry that governs it.
type NamespaceUsage struct {
	Namespace string `json:"namespace"`
	Used      int    `json:"used"`
	Warn      *int32 `json:"warn,omitempty"`
	Limit     *int32 `json:"limit,omitempty"`
	State     string `json:"state"`
}

// CreatePolicyRequest create app policy
type CreatePolicyRequest struct {
	// Name is the unique name of the policy.
	Name        string `json:"name" validate:"checkname"`
	Alias       string `json:"alias"`
	EnvName     string `json:"envName"`
	Description string `json:"description"`
	Type        string `json:"type" validate:"checktype"`
	// Properties json data
	Properties string `json:"properties"`

	// Bind this policy to workflow
	WorkflowPolicyBindings []WorkflowPolicyBinding `json:"workflowPolicyBind"`
}

// SourceBase is a source of an application: an external value its
// properties read with $(source.<name>).
type SourceBase struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Properties is the source's parameter, as a JSON object.
	Properties *model.JSONStruct `json:"properties,omitempty"`
	// AutoUpdate is whether a change to the source's value re-dispatches what
	// reads it; unset follows the controller's default.
	AutoUpdate *bool `json:"autoUpdate,omitempty"`
}

// ListApplicationSourceResponse lists the sources of an application
type ListApplicationSourceResponse struct {
	Sources []*SourceBase `json:"sources"`
}

// CreateSourceRequest adds a source to an application
type CreateSourceRequest struct {
	// Name is the binding expressions read it by, $(source.<name>), so a CEL
	// identifier: clusterInfo, not cluster-info.
	Name string `json:"name" validate:"checkidentifier"`
	Type string `json:"type" validate:"checktype"`
	// Properties json data
	Properties string `json:"properties"`
	// AutoUpdate is the binding's own say; unset follows the controller's default,
	// which a deploy's publishVersion pin holds. True stays live under the pin.
	AutoUpdate *bool `json:"autoUpdate,omitempty"`
}

// UpdateSourceRequest changes the type or parameter of an application source
type UpdateSourceRequest struct {
	Type string `json:"type" validate:"checktype"`
	// Properties json data
	Properties string `json:"properties"`
	// AutoUpdate is the binding's own say; unset follows the controller's default,
	// which a deploy's publishVersion pin holds. True stays live under the pin.
	AutoUpdate *bool `json:"autoUpdate,omitempty"`
}

// WorkflowPolicyBinding define the relation binding relationShip between policy and workflowStep
type WorkflowPolicyBinding struct {
	Name  string   `json:"name"`
	Steps []string `json:"steps"`
}

// UpdatePolicyRequest update policy
type UpdatePolicyRequest struct {
	Alias       string `json:"alias"`
	EnvName     string `json:"envName"`
	Description string `json:"description"`
	Type        string `json:"type" validate:"checktype"`
	// Properties json data
	Properties string `json:"properties"`

	// Bind this policy to workflow
	WorkflowPolicyBindings []WorkflowPolicyBinding `json:"workflowPolicyBind"`
}

// PolicyBase application policy base info
type PolicyBase struct {
	// Name is the unique name of the policy.
	Name        string `json:"name"`
	Alias       string `json:"alias"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Creator     string `json:"creator"`
	// Properties json data
	Properties *model.JSONStruct `json:"properties"`
	CreateTime time.Time         `json:"createTime"`
	UpdateTime time.Time         `json:"updateTime"`
	EnvName    string            `json:"envName"`
}

// DetailPolicyResponse app policy detail model
type DetailPolicyResponse struct {
	PolicyBase
	// Binding relationShip
	WorkflowPolicyBindings []WorkflowPolicyBinding `json:"workflowPolicyBind,omitempty"`
}

// ListApplicationPolicy list app policies
type ListApplicationPolicy struct {
	Policies []*PolicyBase `json:"policies"`
}

// ListPolicyDefinitionResponse list available
type ListPolicyDefinitionResponse struct {
	PolicyDefinitions []PolicyDefinition `json:"policyDefinitions"`
}

// PolicyDefinition application policy definition
type PolicyDefinition struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Parameters  []types.Parameter `json:"parameters"`
}

// CreateWorkflowRequest create workflow  request
type CreateWorkflowRequest struct {
	Name        string         `json:"name" validate:"checkname"`
	Alias       string         `json:"alias" validate:"checkalias" optional:"true"`
	Description string         `json:"description" optional:"true"`
	Steps       []WorkflowStep `json:"steps,omitempty"`
	// Ref names a shared Workflow to run in place of steps; its modes may then
	// be empty, to follow the shared one's.
	Ref     string `json:"ref,omitempty" optional:"true"`
	Mode    string `json:"mode" validate:"omitempty,oneof=DAG StepByStep"`
	SubMode string `json:"subMode" validate:"omitempty,oneof=DAG StepByStep"`
	Default *bool  `json:"default"`
	EnvName string `json:"envName" validate:"checkname"`
}

// UpdateWorkflowRequest update or create application workflow
type UpdateWorkflowRequest struct {
	Alias       string         `json:"alias"  validate:"checkalias" optional:"true"`
	Description string         `json:"description" optional:"true"`
	Steps       []WorkflowStep `json:"steps,omitempty"`
	// Ref names a shared Workflow to run in place of steps; its modes may then
	// be empty, to follow the shared one's.
	Ref     string `json:"ref,omitempty" optional:"true"`
	Mode    string `json:"mode" validate:"omitempty,oneof=DAG StepByStep"`
	SubMode string `json:"subMode" validate:"omitempty,oneof=DAG StepByStep"`
	Default *bool  `json:"default"`
}

// WorkflowStep workflow step config
type WorkflowStep struct {
	WorkflowStepBase `json:",inline"`
	Mode             string             `json:"mode,omitempty" validate:"checkMode"`
	SubSteps         []WorkflowStepBase `json:"subSteps,omitempty"`
	// ForEach repeats the step, or a group's steps, once per item.
	ForEach *wfTypesv1alpha1.ForEach `json:"forEach,omitempty" optional:"true"`
}

// WorkflowStepBase is the step base of workflow
type WorkflowStepBase struct {
	// Name is the unique name of the workflow step.
	Name        string                            `json:"name" validate:"checkname"`
	Alias       string                            `json:"alias" validate:"checkalias" optional:"true"`
	Type        string                            `json:"type" validate:"checkname"`
	Description string                            `json:"description" optional:"true"`
	DependsOn   []string                          `json:"dependsOn" optional:"true"`
	Properties  Properties                        `json:"properties,omitempty"`
	Meta        *wfTypesv1alpha1.WorkflowStepMeta `json:"meta,omitempty" optional:"true"`
	If          string                            `json:"if,omitempty" optional:"true"`
	Timeout     string                            `json:"timeout,omitempty" optional:"true"`
	Inputs      wfTypesv1alpha1.StepInputs        `json:"inputs,omitempty" optional:"true"`
	Outputs     wfTypesv1alpha1.StepOutputs       `json:"outputs,omitempty" optional:"true"`
}

// Properties unmarshal object or string
type Properties map[string]interface{}

// UnmarshalJSON support to unmarshal the string and struct
func (p *Properties) UnmarshalJSON(src []byte) error {
	var tryMap = map[string]interface{}{}
	if err := json.Unmarshal(src, &tryMap); err == nil {
		*p = tryMap
		return nil
	}
	var tryStr string
	err := json.Unmarshal(src, &tryStr)
	if err == nil {
		if err := json.Unmarshal([]byte(tryStr), &tryMap); err != nil {
			return err
		}
		*p = tryMap
		return nil
	}
	return err
}

// DetailWorkflowResponse detail workflow response
type DetailWorkflowResponse struct {
	WorkflowBase
}

// ListWorkflowResponse list application workflows
type ListWorkflowResponse struct {
	Workflows []*WorkflowBase `json:"workflows"`
}

// WorkflowBase workflow base model
type WorkflowBase struct {
	Name        string         `json:"name"`
	Alias       string         `json:"alias"`
	Description string         `json:"description"`
	Enable      bool           `json:"enable"`
	Default     bool           `json:"default"`
	EnvName     string         `json:"envName"`
	CreateTime  time.Time      `json:"createTime"`
	UpdateTime  time.Time      `json:"updateTime"`
	Mode        string         `json:"mode"`
	SubMode     string         `json:"subMode"`
	Steps       []WorkflowStep `json:"steps,omitempty"`
	// Ref names the shared Workflow this one runs, its steps shown in Steps;
	// SharedMode and SharedSubMode are that Workflow's own modes, which apply
	// where Mode and SubMode are empty.
	Ref           string `json:"ref,omitempty"`
	SharedScope   string `json:"sharedScope,omitempty"`
	SharedMode    string `json:"sharedMode,omitempty"`
	SharedSubMode string `json:"sharedSubMode,omitempty"`
}

// SharedWorkflow is a Workflow resource a workflow can reference: the
// project's, in its namespace, or global, in the system namespace. A global
// one is hidden where the project has one of its name, as KubeVela runs that.
type SharedWorkflow struct {
	Name        string         `json:"name"`
	Namespace   string         `json:"namespace"`
	Scope       string         `json:"scope"`
	Alias       string         `json:"alias,omitempty"`
	Description string         `json:"description,omitempty"`
	Hidden      bool           `json:"hidden,omitempty"`
	Mode        string         `json:"mode,omitempty"`
	SubMode     string         `json:"subMode,omitempty"`
	Steps       []WorkflowStep `json:"steps"`
	// UsedBy lists the project's workflows that run this one; UsedElsewhere
	// counts other projects' workflows, which are not named.
	UsedBy        []SharedWorkflowUse `json:"usedBy,omitempty"`
	UsedElsewhere int                 `json:"usedElsewhere,omitempty"`
}

// SharedWorkflowUse is an application workflow that references a shared one.
type SharedWorkflowUse struct {
	AppName       string `json:"appName"`
	AppAlias      string `json:"appAlias,omitempty"`
	WorkflowName  string `json:"workflowName"`
	WorkflowAlias string `json:"workflowAlias,omitempty"`
	EnvName       string `json:"envName"`
}

// ListSharedWorkflowsResponse lists the shared Workflows a workflow can reference.
type ListSharedWorkflowsResponse struct {
	Workflows []SharedWorkflow `json:"workflows"`
	// GlobalUnavailable says the global shared workflows could not be read, so
	// only the project's are listed.
	GlobalUnavailable bool `json:"globalUnavailable,omitempty"`
	// ProjectUnavailable says the environment's Applications run outside the
	// project's namespace, so KubeVela cannot find the project's workflows.
	ProjectUnavailable bool `json:"projectUnavailable,omitempty"`
	// ProjectNamespace is the namespace holding the project's.
	ProjectNamespace string `json:"projectNamespace,omitempty"`
}

// SharedWorkflowRequest creates or updates a shared Workflow. Name is only read
// on create.
type SharedWorkflowRequest struct {
	Name        string         `json:"name" validate:"checkname"`
	Alias       string         `json:"alias" validate:"checkalias" optional:"true"`
	Description string         `json:"description" optional:"true"`
	Mode        string         `json:"mode" validate:"omitempty,oneof=DAG StepByStep"`
	SubMode     string         `json:"subMode" validate:"omitempty,oneof=DAG StepByStep"`
	Steps       []WorkflowStep `json:"steps"`
}

// ListWorkflowRecordsResponse list workflow execution record
type ListWorkflowRecordsResponse struct {
	Records []WorkflowRecord `json:"records"`
	Total   int64            `json:"total"`
}

const (
	// TriggerTypeWeb means trigger by web
	TriggerTypeWeb string = "web"
	// TriggerTypeAPI means trigger by api
	TriggerTypeAPI string = "api"
	// TriggerTypeWebhook means trigger by webhook
	TriggerTypeWebhook string = "webhook"
)

// DetailWorkflowRecordResponse get workflow record detail
type DetailWorkflowRecordResponse struct {
	WorkflowRecord
	DeployTime time.Time `json:"deployTime"`
	DeployUser string    `json:"deployUser"`
	Note       string    `json:"note"`
	// TriggerType the event trigger source, Web or API or Webhook
	TriggerType string `json:"triggerType"`
}

// WorkflowRecordBase workflow record base struct
type WorkflowRecordBase struct {
	Name                string    `json:"name"`
	Namespace           string    `json:"namespace"`
	WorkflowName        string    `json:"workflowName"`
	WorkflowAlias       string    `json:"workflowAlias"`
	ApplicationRevision string    `json:"applicationRevision"`
	StartTime           time.Time `json:"startTime,omitempty"`
	EndTime             time.Time `json:"endTime,omitempty"`
	Status              string    `json:"status"`
	Message             string    `json:"message"`
	Mode                string    `json:"mode"`
}

// WorkflowRecord workflow record
type WorkflowRecord struct {
	WorkflowRecordBase `json:",inline"`
	Steps              []model.WorkflowStepStatus `json:"steps,omitempty"`
}

// ApplicationDeployRequest the application deploy or update event request
type ApplicationDeployRequest struct {
	WorkflowName string `json:"workflowName"`
	// User note message, optional
	Note string `json:"note"`
	// TriggerType the event trigger source, Web or API or Webhook
	TriggerType string `json:"triggerType" validate:"oneof=web api webhook"`
	// Force set to True to ignore unfinished events.
	Force bool `json:"force"`
	// CodeInfo is the source code info of this deploy
	CodeInfo *model.CodeInfo `json:"codeInfo,omitempty"`
	// ImageInfo is the image code info of this deploy
	ImageInfo *model.ImageInfo `json:"imageInfo,omitempty"`
}

// ApplicationDeployResponse application deploy response body
type ApplicationDeployResponse struct {
	ApplicationRevisionBase `json:",inline"`
	WorkflowRecord          WorkflowRecordBase `json:"record"`
	// Warnings are what the API server returned with the admitted Application,
	// such as an admission webhook's notice that a namespace nears its quota.
	Warnings []string `json:"warnings,omitempty"`
}

// ApplicationRollbackResponse the response body that rollback with the revision
type ApplicationRollbackResponse struct {
	WorkflowRecord WorkflowRecordBase `json:"record"`
}

// ApplicationDockerhubWebhookResponse dockerhub webhook response body
type ApplicationDockerhubWebhookResponse struct {
	State       string `json:"state,omitempty"`
	Description string `json:"description,omitempty"`
	Context     string `json:"context,omitempty"`
	TargetURL   string `json:"target_url,omitempty"`
}

// VelaQLViewResponse query response
type VelaQLViewResponse map[string]interface{}

// PutApplicationEnvBindingRequest update app envbinding request body
type PutApplicationEnvBindingRequest struct {
}

// ListApplicationEnvBinding list app envBindings
type ListApplicationEnvBinding struct {
	EnvBindings []*EnvBindingBase `json:"envBindings"`
}

// CreateApplicationEnvbindingRequest new application env
type CreateApplicationEnvbindingRequest struct {
	EnvBinding
}

// CreateApplicationTraitRequest create application trait request
type CreateApplicationTraitRequest struct {
	Type        string `json:"type" validate:"checktype"`
	Alias       string `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Description string `json:"description,omitempty" optional:"true"`
	Properties  string `json:"properties"`
}

// UpdateApplicationTraitRequest update application trait req
type UpdateApplicationTraitRequest struct {
	Alias       string `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Description string `json:"description,omitempty" optional:"true"`
	Properties  string `json:"properties"`
	// UseType renames the trait's type, as Use on a redirected type does.
	UseType string `json:"useType,omitempty" optional:"true"`
}

// ApplicationTrait application trait
type ApplicationTrait struct {
	Type        string `json:"type"`
	Alias       string `json:"alias,omitempty"`
	Description string `json:"description,omitempty"`
	// Properties json data
	Properties *model.JSONStruct `json:"properties"`
	CreateTime time.Time         `json:"createTime"`
	UpdateTime time.Time         `json:"updateTime"`
}

// CreateTargetRequest  create delivery target request body
type CreateTargetRequest struct {
	Name        string                 `json:"name" validate:"checkname"`
	Alias       string                 `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Project     string                 `json:"project" validate:"checkname"`
	Description string                 `json:"description,omitempty" optional:"true"`
	Cluster     *ClusterTarget         `json:"cluster,omitempty"`
	Variable    map[string]interface{} `json:"variable,omitempty"`
}

// UpdateTargetRequest only support full quantity update
type UpdateTargetRequest struct {
	Alias       string                 `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Description string                 `json:"description,omitempty" optional:"true"`
	Variable    map[string]interface{} `json:"variable,omitempty"`
}

// ClusterTarget kubernetes delivery target
type ClusterTarget struct {
	ClusterName string `json:"clusterName" validate:"checkname"`
	Namespace   string `json:"namespace" optional:"true"`
}

// DetailTargetResponse detail Target response
type DetailTargetResponse struct {
	TargetBase
}

// ListTargetResponse list delivery target response body
type ListTargetResponse struct {
	Targets []TargetBase `json:"targets"`
	Total   int64        `json:"total"`
}

// TargetBase Target base model
type TargetBase struct {
	Name         string                 `json:"name"`
	Alias        string                 `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Description  string                 `json:"description,omitempty" optional:"true"`
	Cluster      *ClusterTarget         `json:"cluster,omitempty"`
	ClusterAlias string                 `json:"clusterAlias,omitempty"`
	Variable     map[string]interface{} `json:"variable,omitempty"`
	CreateTime   time.Time              `json:"createTime"`
	UpdateTime   time.Time              `json:"updateTime"`
	AppNum       int64                  `json:"appNum,omitempty"`
	Project      NameAlias              `json:"project"`
}

// ApplicationRevisionBase application revision base spec
type ApplicationRevisionBase struct {
	CreateTime time.Time  `json:"createTime"`
	Version    string     `json:"version"`
	Status     string     `json:"status"`
	Reason     string     `json:"reason,omitempty"`
	DeployUser *NameAlias `json:"deployUser,omitempty"`
	Note       string     `json:"note"`
	EnvName    string     `json:"envName"`
	// TriggerType the event trigger source, Web or API or Webhook
	TriggerType string `json:"triggerType"`
	// WorkflowName deploy controller by workflow
	WorkflowName string `json:"workflowName"`
	// CodeInfo is the code info of this application revision
	CodeInfo *model.CodeInfo `json:"codeInfo,omitempty"`
	// ImageInfo is the image info of this application revision
	ImageInfo *model.ImageInfo `json:"imageInfo,omitempty"`
}

// ListRevisionsResponse list application revisions
type ListRevisionsResponse struct {
	Revisions []ApplicationRevisionBase `json:"revisions"`
	Total     int64                     `json:"total"`
}

// DetailRevisionResponse get application revision detail
type DetailRevisionResponse struct {
	model.ApplicationRevision
	DeployUser NameAlias `json:"deployUser,omitempty"`
}

// SystemInfoResponse get SystemInfo
type SystemInfoResponse struct {
	SystemInfo
	// Mode is what this VelaUX serves: hub, or portal.
	Mode          string        `json:"mode,omitempty"`
	SystemVersion SystemVersion `json:"systemVersion"`
	StatisticInfo StatisticInfo `json:"statisticInfo,omitempty"`
	// Capabilities are what the cluster's KubeVela controller can do.
	Capabilities ControllerCapabilities `json:"capabilities"`
}

// SystemInfo system info
type SystemInfo struct {
	PlatformID                  string             `json:"platformID"`
	EnableCollection            bool               `json:"enableCollection"`
	LoginType                   string             `json:"loginType" validate:"oneof=dex local"`
	InstallTime                 time.Time          `json:"installTime,omitempty"`
	DexUserDefaultProjects      []model.ProjectRef `json:"dexUserDefaultProjects,omitempty"`
	DexUserDefaultPlatformRoles []string           `json:"dexUserDefaultPlatformRoles,omitempty"`
	// ExperimentalFeatures are the experimental features switched on.
	ExperimentalFeatures []string `json:"experimentalFeatures,omitempty"`
	// ExperimentalAvailable are the experimental features an admin may switch
	// on here: those whose feature gate VelaUX was started with.
	ExperimentalAvailable []string `json:"experimentalAvailable,omitempty"`
	// SSOOnly is password sign-in switched off.
	SSOOnly bool `json:"ssoOnly,omitempty"`
	// LoginSetByInstall is the sign-in set by the install, not changeable here.
	LoginSetByInstall bool `json:"loginSetByInstall,omitempty"`
}

// PasswordSignInRequest allows or stops password sign-in under SSO by dex.
type PasswordSignInRequest struct {
	Allowed bool `json:"allowed"`
	// EndSessions, when stopping it, refuses every password session from now
	// on rather than letting each run out.
	EndSessions bool `json:"endSessions"`
}

// ExperimentalFeatureRequest switches an experimental feature on or off.
type ExperimentalFeatureRequest struct {
	Enabled bool `json:"enabled"`
}

// StatisticInfo generated by cronJob running in backend
type StatisticInfo struct {
	ClusterCount               string            `json:"clusterCount,omitempty"`
	AppCount                   string            `json:"appCount,omitempty"`
	EnableAddonList            map[string]string `json:"enableAddonList,omitempty"`
	ComponentDefinitionTopList []string          `json:"componentDefinitionTopList,omitempty"`
	TraitDefinitionTopList     []string          `json:"traitDefinitionTopList,omitempty"`
	WorkflowDefinitionTopList  []string          `json:"workflowDefinitionTopList,omitempty"`
	PolicyDefinitionTopList    []string          `json:"policyDefinitionTopList,omitempty"`
	UpdateTime                 time.Time         `json:"updateTime,omitempty"`
}

// SystemInfoRequest request by update SystemInfo
type SystemInfoRequest struct {
	EnableCollection       bool               `json:"enableCollection"`
	LoginType              string             `json:"loginType"`
	VelaAddress            string             `json:"velaAddress,omitempty"`
	DexUserDefaultProjects []model.ProjectRef `json:"dexUserDefaultProjects,omitempty"`
}

// SystemVersion contains KubeVela version
type SystemVersion struct {
	// VelaVersion is the KubeVela library VelaUX was built with.
	VelaVersion string `json:"velaVersion"`
	GitVersion  string `json:"gitVersion"`
	// KubeVelaVersion is the KubeVela controller's, as installed on the cluster.
	KubeVelaVersion string `json:"kubeVelaVersion,omitempty"`
}

// ControllerCapabilities are the features of the cluster's KubeVela controller
// that VelaUX offers only where it has them.
type ControllerCapabilities struct {
	// VelaCoreVersion is the controller's image tag, empty when it cannot be read.
	VelaCoreVersion string `json:"velaCoreVersion,omitempty"`
	// ReconcileInterval is whether it honours an Application's resync interval.
	ReconcileInterval bool `json:"reconcileInterval"`
	// WorkflowRestart is whether it restarts an Application's workflow on request.
	WorkflowRestart bool `json:"workflowRestart"`
	// WorkflowLoops is whether it runs a workflow step's forEach.
	WorkflowLoops bool `json:"workflowLoops"`
	// GlobalSharedWorkflows is whether it finds a workflowRef in the system
	// namespace when the Application's namespace has no Workflow of that name.
	GlobalSharedWorkflows bool `json:"globalSharedWorkflows"`
}

// ChartVersionListResponse contains helm chart versions info
type ChartVersionListResponse struct {
	Versions repo.ChartVersions `json:"versions"`
}

// SimpleResponse simple response model for temporary
type SimpleResponse struct {
	Status string `json:"status"`
}

// LoginRequest is the request body for login
type LoginRequest struct {
	Code     string `json:"code,omitempty" optional:"true"`
	Username string `json:"username,omitempty" optional:"true"`
	Password string `json:"password,omitempty" optional:"true"`
}

// LoginResponse is the response of login request
type LoginResponse struct {
	User         *UserBase `json:"user"`
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
}

// RefreshTokenResponse is the response of refresh token request
type RefreshTokenResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// DexConfigResponse is the response of dex config. The login page reads it before anyone signs
// in, so it holds only what the browser sees in the authorize redirect, never the client secret.
type DexConfigResponse struct {
	ClientID    string `json:"clientID"`
	RedirectURL string `json:"redirectURL"`
	Issuer      string `json:"issuer"`
}

// DetailUserResponse is the response of user detail
type DetailUserResponse struct {
	UserBase
	Projects []*UserProjectBase `json:"projects"`
	Roles    []NameAlias        `json:"roles"`
}

// UserProjectBase user project base model
type UserProjectBase struct {
	Name        string      `json:"name"`
	Alias       string      `json:"alias"`
	Description string      `json:"description"`
	JoinTime    time.Time   `json:"joinTime"`
	Owner       NameAlias   `json:"owner,omitempty"`
	Roles       []NameAlias `json:"roles"`
}

// ProjectUserBase project user base
type ProjectUserBase struct {
	UserName   string    `json:"name"`
	UserAlias  string    `json:"alias"`
	UserRoles  []string  `json:"userRoles"`
	CreateTime time.Time `json:"createTime"`
	UpdateTime time.Time `json:"updateTime"`
}

// ListProjectUsersResponse the response body that list users belong to a project
type ListProjectUsersResponse struct {
	Users []*ProjectUserBase `json:"users"`
	Total int64              `json:"total"`
}

// CreateUserRequest create user request
type CreateUserRequest struct {
	Name     string   `json:"name" validate:"checkname"`
	Alias    string   `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Email    string   `json:"email" validate:"checkemail"`
	Password string   `json:"password" validate:"checkpassword"`
	Roles    []string `json:"roles"`
	// Service makes a service account, with no password or email.
	Service bool `json:"service,omitempty" optional:"true"`
	// CallLimit is the user's own limit on calls, in place of the server's.
	CallLimit *CallLimit `json:"callLimit,omitempty" optional:"true"`
}

// CallLimit is how often a caller may call: PerSecond calls a second, in
// bursts of up to Burst. A PerSecond of 0 is no limit.
type CallLimit struct {
	PerSecond float64 `json:"perSecond"`
	Burst     int     `json:"burst"`
}

// UpdateUserRequest update user request
type UpdateUserRequest struct {
	Alias    string    `json:"alias,omitempty" optional:"true"`
	Password string    `json:"password,omitempty" validate:"checkpassword" optional:"true"`
	Email    string    `json:"email,omitempty" validate:"checkemail" optional:"true"`
	Roles    *[]string `json:"roles"`
	// CallLimit sets the user's own limit on calls, when given.
	CallLimit *CallLimit `json:"callLimit,omitempty" optional:"true"`
	// DefaultCallLimit puts the user back on the server's limit.
	DefaultCallLimit bool `json:"defaultCallLimit,omitempty" optional:"true"`
}

// ListUserResponse list user response
type ListUserResponse struct {
	Users []*DetailUserResponse `json:"users"`
	Total int64                 `json:"total"`
}

// UserBase is the base info of user
type UserBase struct {
	CreateTime    time.Time `json:"createTime"`
	LastLoginTime time.Time `json:"lastLoginTime"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Alias         string    `json:"alias,omitempty"`
	Disabled      bool      `json:"disabled"`
	// Service is a service account, which acts only through service access keys.
	Service bool `json:"service,omitempty"`
	// FromPortal is a service account made for a Global Portal's account of the same name.
	FromPortal bool `json:"fromPortal,omitempty"`
	// Installed is a service account the install declares for its token integrations.
	Installed bool `json:"installed,omitempty"`
	// CallLimit is the user's own limit on calls; absent is the server's.
	CallLimit *CallLimit `json:"callLimit,omitempty"`
	// SignIn is how the user last signed in: password, or sso: and the connector.
	SignIn string `json:"signIn,omitempty"`
	// Provisioned is a user an identity provider manages over SCIM.
	Provisioned bool `json:"provisioned,omitempty"`
	// SignInGroups are the groups the user last signed in with; ScimGroups,
	// the groups SCIM gives them.
	SignInGroups []string `json:"signInGroups,omitempty"`
	ScimGroups   []string `json:"scimGroups,omitempty"`
}

// ListUserOptions list user options
type ListUserOptions struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Alias string `json:"alias"`
}

// GetLoginTypeResponse get login type response
type GetLoginTypeResponse struct {
	LoginType string `json:"loginType"`
}

// AddProjectUserRequest the request body that add user to project
type AddProjectUserRequest struct {
	UserName  string   `json:"userName" validate:"checkname"`
	UserRoles []string `json:"userRoles"`
}

// UpdateProjectUserRequest the request body that update user role in a project
type UpdateProjectUserRequest struct {
	UserRoles []string `json:"userRoles"`
}

// CreateRoleRequest the request body that create a role
type CreateRoleRequest struct {
	Name        string   `json:"name" validate:"checkname"`
	Alias       string   `json:"alias" validate:"checkalias"`
	Permissions []string `json:"permissions"`
}

// UpdateRoleRequest the request body that update a role
type UpdateRoleRequest struct {
	Alias       string   `json:"alias" validate:"checkalias"`
	Permissions []string `json:"permissions"`
}

// RoleBase the base struct of role
type RoleBase struct {
	CreateTime  time.Time   `json:"createTime"`
	UpdateTime  time.Time   `json:"updateTime"`
	Name        string      `json:"name"`
	Alias       string      `json:"alias,omitempty"`
	Permissions []NameAlias `json:"permissions"`
}

// ListRolesResponse the response body of list roles
type ListRolesResponse struct {
	Total int64       `json:"total"`
	Roles []*RoleBase `json:"roles"`
}

// PermissionTemplateBase the perm policy template base struct
type PermissionTemplateBase struct {
	Name       string    `json:"name"`
	Alias      string    `json:"alias"`
	Resources  []string  `json:"resources"`
	Actions    []string  `json:"actions"`
	Effect     string    `json:"effect"`
	CreateTime time.Time `json:"createTime"`
	UpdateTime time.Time `json:"updateTime"`
}

// PermissionBase the perm policy base struct
type PermissionBase struct {
	Name       string    `json:"name"`
	Alias      string    `json:"alias"`
	Resources  []string  `json:"resources"`
	Actions    []string  `json:"actions"`
	Effect     string    `json:"effect"`
	CreateTime time.Time `json:"createTime"`
	UpdateTime time.Time `json:"updateTime"`
}

// UpdatePermissionRequest the request body that updating a permission policy
type UpdatePermissionRequest struct {
	Alias     string   `json:"alias" validate:"checkalias"`
	Resources []string `json:"resources"`
	Actions   []string `json:"actions"`
	Effect    string   `json:"effect" validate:"oneof=Allow Deny"`
}

// CreatePermissionRequest the request body that creating a permission policy
type CreatePermissionRequest struct {
	Name      string   `json:"name" validate:"checkname"`
	Alias     string   `json:"alias" validate:"checkalias"`
	Resources []string `json:"resources"`
	Actions   []string `json:"actions"`
	Effect    string   `json:"effect" validate:"oneof=Allow Deny"`
}

// LoginUserInfoResponse the response body of login user info
type LoginUserInfoResponse struct {
	UserBase
	Projects            []*UserProjectBase          `json:"projects"`
	PlatformPermissions []PermissionBase            `json:"platformPermissions"`
	ProjectPermissions  map[string][]PermissionBase `json:"projectPermissions"`
}

// AdminConfiguredResponse the response body of check admin configured
type AdminConfiguredResponse struct {
	Configured bool `json:"configured"`
}

// InitAdminRequest the request body of init admin
type InitAdminRequest struct {
	Name     string `json:"name" validate:"checkname"`
	Password string `json:"password" validate:"checkpassword"`
	Email    string `json:"email" validate:"checkemail"`
}

// InitAdminResponse the response body of init admin
type InitAdminResponse struct {
	Success bool `json:"success"`
}

// ChartRepoResponse the response body of  chart repo
type ChartRepoResponse struct {
	URL        string `json:"url"`
	SecretName string `json:"secretName"`
}

// ChartRepoResponseList the response body of list chart repo
type ChartRepoResponseList struct {
	ChartRepoResponse []*ChartRepoResponse `json:"repos"`
}

// ImageInfo the docker image info
type ImageInfo struct {
	Name        string                 `json:"name"`
	SecretNames []string               `json:"secretNames"`
	Registry    string                 `json:"registry"`
	Message     string                 `json:"message,omitempty"`
	Info        *registryv1.ConfigFile `json:"info,omitempty"`
	Size        int64                  `json:"size"`
	Manifest    *registryv1.Manifest   `json:"manifest"`
}

// ImageRegistry the image repository info
type ImageRegistry struct {
	Name       string         `json:"name"`
	SecretName string         `json:"secretName"`
	Domain     string         `json:"domain"`
	Secret     *corev1.Secret `json:"-"`
}

// ListImageRegistryResponse the response struct of listing the image registries
type ListImageRegistryResponse struct {
	Registries []ImageRegistry `json:"registries"`
}

// CloudShellPrepareResponse the response for the cloud shell environment creation
type CloudShellPrepareResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// ConfigType define the format for listing configuration types
type ConfigType struct {
	Definitions []string `json:"definitions"`
	Alias       string   `json:"alias"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
}

// TerraformProvider define the metadata of a terraform provider
type TerraformProvider struct {
	Name       string    `json:"name"`
	Region     string    `json:"region"`
	Provider   string    `json:"provider"`
	CreateTime time.Time `json:"createTime"`
}

// ListTerraformProviderResponse is the response body for listing the terraform provider
type ListTerraformProviderResponse struct {
	Providers []*TerraformProvider `json:"providers"`
}

// NamespacedName the name is required and the namespace is optional
type NamespacedName struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace" optional:"true"`
}

// CreateConfigDistributionRequest the request body of applying the distribution job.
type CreateConfigDistributionRequest struct {
	Name    string            `json:"name"`
	Configs []*NamespacedName `json:"configs"`
	Targets []*ClusterTarget  `json:"targets"`
}

// ListConfigDistributionResponse is the response body for listing the distribution
type ListConfigDistributionResponse struct {
	Distributions []*config.Distribution `json:"distributions"`
}

/********************/
/* Pipeline Structs */
/********************/

// PipelineMeta is metadata of pipeline
type PipelineMeta struct {
	Name        string    `json:"name"`
	Alias       string    `json:"alias"`
	Project     NameAlias `json:"project"`
	Description string    `json:"description"`
	CreateTime  time.Time `json:"createTime"`
}

// PipelineBase is the base info of pipeline
type PipelineBase struct {
	PipelineMeta `json:",inline"`
	Spec         model.WorkflowSpec `json:"spec"`
}

// RunStatInfo is the pipeline run statistics info
type RunStatInfo struct {
	Total   int `json:"total"`
	Success int `json:"success"`
	Fail    int `json:"fail"`
}

// RunStat is the statistics of the pipeline in seven days
type RunStat struct {
	ActiveNum int           `json:"activeNum"`
	Total     RunStatInfo   `json:"total"`
	Week      []RunStatInfo `json:"week"`
}

// CreatePipelineRequest is the request body of creating pipeline
type CreatePipelineRequest struct {
	Name        string             `json:"name" validate:"checkname"`
	Alias       string             `json:"alias" validate:"checkalias" optional:"true"`
	Description string             `json:"description" optional:"true"`
	Spec        model.WorkflowSpec `json:"spec"`
}

// PipelineMetaResponse is the response body contains PipelineMeta
type PipelineMetaResponse struct {
	PipelineMeta `json:",inline"`
}

// ListPipelineRequest is the request body of listing pipeline
type ListPipelineRequest struct {
	Projects []string `json:"projects" optional:"true"`
	Query    string   `json:"query" optional:"true"`
	Detailed bool     `json:"detailed" optional:"true"`
}

// ListPipelineResponse is the response body of listing pipeline
type ListPipelineResponse struct {
	Total     int                `json:"total"`
	Pipelines []PipelineListItem `json:"pipelines"`
}

// PipelineListItem is the item of pipeline list
type PipelineListItem struct {
	PipelineMeta `json:",inline"`
	Info         PipelineInfo `json:"info"`
}

// UpdatePipelineRequest is the request body of updating pipeline
type UpdatePipelineRequest struct {
	Alias       string             `json:"alias" validate:"checkalias" optional:"true"`
	Description string             `json:"description" optional:"true"`
	Spec        model.WorkflowSpec `json:"spec" optional:"true"`
}

// GetPipelineResponse is the response body of getting pipeline
type GetPipelineResponse struct {
	PipelineBase `json:",inline"`
	PipelineInfo `json:"info"`
}

// PipelineInfo is the info of pipeline
type PipelineInfo struct {
	LastRun *PipelineRun `json:"lastRun"`
	RunStat RunStat      `json:"runStat"`
}

/***********************/
/* PipelineRun Structs */
/***********************/

// PipelineRunBriefing is the brief info of the pipeline run, contains run name and brief status
type PipelineRunBriefing struct {
	PipelineRunName string                            `json:"pipelineRunName"`
	Finished        bool                              `json:"finished"`
	Phase           workflowv1alpha1.WorkflowRunPhase `json:"phase"`
	Message         string                            `json:"message"`
	StartTime       metav1.Time                       `json:"startTime"`
	EndTime         metav1.Time                       `json:"endTime"`
	ContextName     string                            `json:"contextName"`
	ContextValues   []model.Value                     `json:"contextValues"`
}

// PipelineRunMeta is the metadata of pipeline run
type PipelineRunMeta struct {
	PipelineName    string    `json:"pipelineName"`
	Project         NameAlias `json:"project"`
	PipelineRunName string    `json:"pipelineRunName"`
}

// PipelineRun is the info of pipeline run
type PipelineRun struct {
	PipelineRunBase `json:",inline"`
	Status          workflowv1alpha1.WorkflowRunStatus `json:"status"`
	// Loops are the run's forEach steps by name: the items each resolved, and the
	// item each of its passes ran for.
	Loops map[string]PipelineRunLoop `json:"loops,omitempty"`
}

// PipelineRunStatus is a pipeline run's status, with its loops.
type PipelineRunStatus struct {
	workflowv1alpha1.WorkflowRunStatus `json:",inline"`
	Loops                              map[string]PipelineRunLoop `json:"loops,omitempty"`
}

// PipelineRunLoop is one forEach step of a pipeline run.
type PipelineRunLoop struct {
	model.LoopStatus `json:",inline"`
	// Iterations is the index of the item each pass ran for, by pass name.
	Iterations map[string]int `json:"iterations,omitempty"`
}

// PipelineRunBase is the base info of pipeline run
type PipelineRunBase struct {
	PipelineRunMeta `json:",inline"`
	// Record marks the run of the pipeline
	Record        int64                            `json:"record"`
	ContextName   string                           `json:"contextName"`
	ContextValues []model.Value                    `json:"contextValues"`
	Spec          workflowv1alpha1.WorkflowRunSpec `json:"spec"`
}

// RunPipelineRequest is the request body of running pipeline
type RunPipelineRequest struct {
	// Mode is the mode of the pipeline run. Available values are: "StepByStep", "DAG" for both `step` and `subStep`
	// default: "StepByStep" for `step`, "DAG" for `subStep`
	Mode        wfTypesv1alpha1.WorkflowExecuteMode `json:"mode" optional:"true"`
	ContextName string                              `json:"contextName"`
}

// ListPipelineRunResponse is the response body of listing pipeline run
type ListPipelineRunResponse struct {
	Total int64                 `json:"total"`
	Runs  []PipelineRunBriefing `json:"runs"`
}

// GetPipelineRunLogResponse is the response body of getting pipeline run log
type GetPipelineRunLogResponse struct {
	StepBase  `json:",inline"`
	LogSource string `json:"source"`
	Log       string `json:"log"`
}

// GetPipelineRunOutputResponse is the response body of getting pipeline run output
type GetPipelineRunOutputResponse struct {
	StepOutputs []StepOutputBase `json:"outputs"`
}

// GetPipelineRunInputResponse is the response body of getting pipeline run input
type GetPipelineRunInputResponse struct {
	StepInputs []StepInputBase `json:"inputs"`
}

// StepBase is the base info of step
type StepBase struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Phase string `json:"phase"`
}

// StepOutputBase is the output of step
type StepOutputBase struct {
	StepBase `json:",inline"`
	Values   []OutputVar `json:"values"`
}

// StepInputBase is the input of step
type StepInputBase struct {
	StepBase `json:",inline"`
	Values   []InputVar `json:"values"`
}

// OutputVar is one output var
type OutputVar struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	ValueFrom string `json:"valueFrom"`
}

// InputVar is one input var
type InputVar struct {
	From         string `json:"from"`
	FromStep     string `json:"fromStep"`
	ParameterKey string `json:"parameterKey"`
	Value        string `json:"value"`
}

/*******************/
/* Context Structs */
/*******************/

// Context is an internal struct for the context
type Context struct {
	Name   string        `json:"name"`
	Values []model.Value `json:"values"`
}

// CreateContextValuesRequest is the request body of creating context values
type CreateContextValuesRequest struct {
	Name   string        `json:"name"`
	Values []model.Value `json:"values"`
}

// UpdateContextValuesRequest is the request body of updating context values
type UpdateContextValuesRequest struct {
	Values []model.Value `json:"values"`
}

// ContextNameResponse is the response body of getting context name
type ContextNameResponse struct {
	Name string `json:"name"`
}

// ListContextValueResponse is the response body of listing context values
type ListContextValueResponse struct {
	Total    int                      `json:"total"`
	Contexts map[string][]model.Value `json:"contexts"`
}

// ManagedPluginDTO the model for the plugin manager.
type ManagedPluginDTO struct {
	pluginTypes.JSONData
	Class         pluginTypes.Class `json:"class"`
	DefaultNavURL string            `json:"defaultNavURL"`
	// SystemJS fields
	Module  string `json:"module"`
	BaseURL string `json:"baseURL"`
	// Settings
	Enabled          bool                   `json:"enabled"`
	JSONSetting      map[string]interface{} `json:"jsonSetting"`
	SecureJSONFields map[string]bool        `json:"secureJsonFields"`
}

// PluginDTO the model for the common user.
type PluginDTO struct {
	ID   string           `json:"id"`
	Type pluginTypes.Type `json:"type"`
	// there are four sub types in the definition plugin type, includes: component, trait, policy ,and workflow-step.
	SubType string `json:"subType"`
	// Definitions lists the definitions whose properties form a definition plugin replaces.
	Definitions   []pluginTypes.DefinitionRef `json:"definitions,omitempty"`
	Name          string                      `json:"name"`
	Info          pluginTypes.Info            `json:"info"`
	Includes      []*pluginTypes.Includes     `json:"includes"`
	Category      string                      `json:"category"`
	DefaultNavURL string                      `json:"defaultNavURL"`
	// SystemJS fields
	Module  string `json:"module"`
	BaseURL string `json:"baseURL"`
}

// ListPluginResponse -
type ListPluginResponse struct {
	Plugins []PluginDTO `json:"plugins"`
}

// ListManagedPluginResponse -
type ListManagedPluginResponse struct {
	Plugins []ManagedPluginDTO `json:"plugins"`
}

// PluginSettingResponse plugin setting response model
type PluginSettingResponse struct {
	JSONData         map[string]interface{} `json:"jsonData"`
	SecureJSONFields map[string]bool        `json:"secureJsonFields"`
}

// PluginSetRequest plugin setting request model
type PluginSetRequest struct {
	JSONData       map[string]interface{} `json:"jsonData"`
	SecureJSONData map[string]interface{} `json:"secureJsonData"`
}

// PluginEnableRequest plugin enable request model
type PluginEnableRequest PluginSetRequest

// InstallPluginRequest requests for installation of VelaUX plugin
type InstallPluginRequest struct {
	URL     string                 `json:"url"`
	Disable bool                   `json:"disable,omitempty"`
	Options *velacommon.HTTPOption `json:"options,omitempty"`
}

// ExpressionEnvResponse is what a form needs to edit $( ) expressions for one
// surface of an application.
type ExpressionEnvResponse struct {
	// Enabled says this server offers expression editing at all.
	Enabled bool `json:"enabled"`
	// OptedIn says the application reads expressions: it carries the
	// app.oam.dev/cel-expressions annotation.
	OptedIn bool   `json:"optedIn"`
	Surface string `json:"surface"`
	// Variables are the roots an expression may read, with their fields.
	Variables []*ExpressionVariable `json:"variables"`
}

// DefinitionCUEResponse is a definition as CUE, as vela def get writes it.
type DefinitionCUEResponse struct {
	CUE string `json:"cue"`
}

// DefinitionDocResponse is a definition's reference documentation, in Markdown.
type DefinitionDocResponse struct {
	Markdown string `json:"markdown"`
}

// ExpressionVariable is a value an expression can read, and its fields.
type ExpressionVariable struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	// Schema is the value's type as its CUE schema declares it.
	Schema   string                `json:"schema,omitempty"`
	Children []*ExpressionVariable `json:"children,omitempty"`
}

// ExpressionOptInRequest turns an application's reading of $( ) expressions
// on or off.
type ExpressionOptInRequest struct {
	Enabled bool `json:"enabled"`
}

// ExpressionCheckRequest asks whether a property value's expressions compile
// and what its value's type is.
type ExpressionCheckRequest struct {
	Surface string `json:"surface" validate:"required"`
	// Value is the property value as written, $( ) and all.
	Value string `json:"value"`
	// Kind is the type the parameter expects: string, integer, number,
	// boolean, or empty for any.
	Kind string `json:"kind,omitempty"`
	// Source names the source the value is written in, on the source surface:
	// it reads only the sources declared before it.
	Source string `json:"source,omitempty"`
	// Component names the component the value is written in, or the one its
	// trait is on: it cannot read its own output.
	Component string `json:"component,omitempty"`
	// Required is whether the parameter must be set: a read that may be absent
	// feeding it is refused unless has() guards it.
	Required bool `json:"required,omitempty"`
	ExpressionStep
}

// ExpressionStep is where a workflow step's value sits, for the steps and each
// roots: every field is optional, and a request without them reads neither.
type ExpressionStep struct {
	// Step names the step the value is written in, which cannot read its own
	// outputs.
	Step string `json:"step,omitempty"`
	// LoopBody is whether the step runs once per item: a step with forEach, or a
	// sub-step of a group with one. Only a loop body reads each.
	LoopBody bool `json:"loopBody,omitempty"`
	// ForEachItems is the loop's forEach items as written: a list, or a string
	// holding one $( ) expression. each.item is typed from it.
	ForEachItems json.RawMessage `json:"forEachItems,omitempty"`
	// Steps is the workflow's steps and the outputs each declares, a group's
	// steps under it. When given, a step's reads are judged as the workflow
	// judges them: a read of a step or output not among them, of the step itself,
	// or of one it cannot wait for is refused.
	Steps []ExpressionStepOutputs `json:"steps,omitempty"`
	// Mode and SubMode are how the workflow's steps, and its groups' steps, run:
	// StepByStep or DAG. Left out, steps run in order and a group's in parallel.
	Mode    string `json:"mode,omitempty"`
	SubMode string `json:"subMode,omitempty"`
	// Condition is whether the value is the step's if. One that is a whole $( )
	// expression must be a bool; any other is CUE, which the check does not read.
	Condition bool `json:"condition,omitempty"`
}

// ExpressionStepOutputs is a workflow step and the outputs it declares, with
// what decides which steps it can wait for: its dependsOn, whether it loops, and
// for a group, its steps and how they run.
type ExpressionStepOutputs struct {
	Name      string   `json:"name"`
	Outputs   []string `json:"outputs,omitempty"`
	DependsOn []string `json:"dependsOn,omitempty"`
	// ForEach is whether the step, or the group, runs once per item.
	ForEach  bool                    `json:"forEach,omitempty"`
	SubSteps []ExpressionStepOutputs `json:"subSteps,omitempty"`
	// Mode is how a group's steps run, StepByStep or DAG, when it sets one.
	Mode string `json:"mode,omitempty"`
}

// ExpressionCheckResponse reports on a property value's expressions.
type ExpressionCheckResponse struct {
	// Type is the value's type once its expressions are evaluated.
	Type   string             `json:"type,omitempty"`
	Issues []*ExpressionIssue `json:"issues,omitempty"`
}

// ExpressionIssue is a problem in a property value, at a position in it.
type ExpressionIssue struct {
	Message string `json:"message"`
	// Start and End are character offsets into the value.
	Start int `json:"start"`
	End   int `json:"end"`
	// Warning is set for an issue that does not stop the value being used.
	Warning bool `json:"warning,omitempty"`
	// Fix, where there is one, replaces the text from Start to End.
	Fix string `json:"fix,omitempty"`
}

// Customisation is how this VelaUX is branded, kept in the ConfigMap it names.
type Customisation struct {
	// PageTitle is the browser tab's title.
	PageTitle string `json:"pageTitle,omitempty"`
	// LogoURL replaces the KubeVela wordmark; an http(s), data or same-origin URL.
	LogoURL string `json:"logoURL,omitempty"`
	// IconURL replaces the sail mark shown when the sidebar is minimised.
	IconURL string `json:"iconURL,omitempty"`
	// SidebarColor is the sidebar's background, a hex colour; its text is
	// light or dark to suit.
	SidebarColor string `json:"sidebarColor,omitempty"`
	// AccentColor marks the current page and highlights, a hex colour.
	AccentColor string `json:"accentColor,omitempty"`
	// ShowComingSoon lists the menu items not built yet, greyed out; they are
	// hidden unless it is set.
	ShowComingSoon bool `json:"showComingSoon,omitempty"`
	// Terminology renames the UI's words, keyed by the word as the UI writes it
	// in the singular: Application, Environment, Cluster.
	Terminology map[string]Term `json:"terminology,omitempty"`
	// TerminologyError says why the stored terminology was ignored, where it
	// cannot be read; it is never stored.
	TerminologyError string `json:"terminologyError,omitempty"`
	// Warnings say which other stored values were ignored, and why; they are
	// never stored.
	Warnings []string `json:"warnings,omitempty"`
	// ResourceVersion is the stored ConfigMap's version as read. A save that
	// sends it is refused if the ConfigMap has changed since; one without it
	// saves regardless.
	ResourceVersion string `json:"resourceVersion,omitempty"`
	// ConfigMap is the ConfigMap in vela-system the branding is kept in; it is
	// never stored.
	ConfigMap string `json:"configMap,omitempty"`
}

// Term is the singular and plural a renamed word takes.
type Term struct {
	Singular string `json:"singular"`
	Plural   string `json:"plural"`
}

// PackageBase is a CUE package a definition can import: a Package resource in
// the cluster, or one built into KubeVela.
type PackageBase struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
	// Path is what a definition imports it as.
	Path    string `json:"path"`
	Builtin bool   `json:"builtin,omitempty"`
	// UsedBy names what can import a built-in package: components (with traits
	// and sources) or workflow steps.
	UsedBy []string `json:"usedBy,omitempty"`
	// Variant tells apart the built-in packages sharing a path: the one
	// components import and the one workflow steps do, where they differ.
	Variant    string           `json:"variant,omitempty"`
	Provider   *PackageProvider `json:"provider,omitempty"`
	Functions  int              `json:"functions"`
	Files      int              `json:"files"`
	CreateTime *time.Time       `json:"createTime,omitempty"`
}

// PackageProvider is the external server that runs a package's functions.
// Header values are left out: they often carry credentials.
type PackageProvider struct {
	Protocol string   `json:"protocol"`
	Endpoint string   `json:"endpoint"`
	Headers  []string `json:"headers,omitempty"`
}

// PackageField is one field of a function's parameters or results, or of a
// type, with its type as declared.
type PackageField struct {
	Name        string          `json:"name"`
	Type        string          `json:"type,omitempty"`
	Optional    bool            `json:"optional,omitempty"`
	Description string          `json:"description,omitempty"`
	Fields      []*PackageField `json:"fields,omitempty"`
}

// PackageFunction is a definition a package's provider runs: #do names the
// operation, $params what it takes and $returns what it gives back. Where one
// of those is not a struct, its type stands in the Type field instead.
type PackageFunction struct {
	Name        string          `json:"name"`
	Do          string          `json:"do"`
	Provider    string          `json:"provider,omitempty"`
	Description string          `json:"description,omitempty"`
	Params      []*PackageField `json:"params,omitempty"`
	ParamsType  string          `json:"paramsType,omitempty"`
	Returns     []*PackageField `json:"returns,omitempty"`
	ReturnsType string          `json:"returnsType,omitempty"`
	// Usage is how a definition calls it, with its required parameters.
	Usage string `json:"usage"`
}

// PackageType is a definition in a package that is not a function.
type PackageType struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Type        string          `json:"type,omitempty"`
	Fields      []*PackageField `json:"fields,omitempty"`
}

// PackageFile is one of a package's CUE files.
type PackageFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// PackageDetail is a package with what it offers.
type PackageDetail struct {
	PackageBase
	// PackageName is the name its files declare, which a definition writes
	// before a function: mysql.#ListTables.
	PackageName string             `json:"packageName,omitempty"`
	Functions   []*PackageFunction `json:"functionList"`
	Types       []*PackageType     `json:"types"`
	FileList    []*PackageFile     `json:"fileList"`
	// Issue is why the package's files could not be read, where they could not.
	Issue string `json:"issue,omitempty"`
}

// ListPackagesResponse lists the packages.
type ListPackagesResponse struct {
	Packages []*PackageBase `json:"packages"`
}

// DataFlowEnd is one end of a data flow: a source binding or a component, at
// a placement where one is known.
type DataFlowEnd struct {
	// Kind is source or component.
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Cluster   string `json:"cluster,omitempty"`
	Namespace string `json:"namespace,omitempty"`
}

// DataFlowItem is one value moving along a flow: what was read from the
// producer, and which of the reader's properties received it.
type DataFlowItem struct {
	Read     string `json:"read"`
	Property string `json:"property,omitempty"`
	// Trait names the reader's trait that read it, where a trait did.
	Trait string `json:"trait,omitempty"`
	// Value is what was read, where KubeVela records it (sources), redacted as
	// it redacts it.
	Value interface{} `json:"value,omitempty"`
}

// DataFlow is what moves from one producer to one reader, and how: source,
// expression ($(component...)), inputs (outputs to inputs) or dependsOn (order
// only, no data).
type DataFlow struct {
	From  DataFlowEnd    `json:"from"`
	To    DataFlowEnd    `json:"to"`
	Via   string         `json:"via"`
	Items []DataFlowItem `json:"items"`
}

// ApplicationDataFlowsResponse is what moves between an env's sources and components.
type ApplicationDataFlowsResponse struct {
	Flows []*DataFlow `json:"flows"`
}

// ReportMeta is a report in the catalogue: a labelled ConfigMap, global in
// vela-system or local in the project's namespace.
type ReportMeta struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Scope is local or global; a global report is hidden where a local one
	// has its name.
	Scope  string `json:"scope"`
	Hidden bool   `json:"hidden,omitempty"`
	// Error says why the report cannot be run, where its CUE is not a report.
	Error string `json:"error,omitempty"`
	// Parameters is the form for the report's parameter block, if it has one.
	Parameters schema.UISchema `json:"parameters,omitempty"`
}

// ListReportsResponse is the catalogue of reports for a project.
type ListReportsResponse struct {
	Reports []ReportMeta `json:"reports"`
	// GlobalUnavailable says the global reports could not be read.
	GlobalUnavailable bool `json:"globalUnavailable,omitempty"`
}

// ReportColumn is a column of a report's table.
type ReportColumn struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Format string `json:"format,omitempty"`
}

// ReportRow is a row of a report's table, with a link per column that has one.
type ReportRow struct {
	Values map[string]interface{} `json:"values"`
	Links  map[string]string      `json:"links,omitempty"`
}

// ReportPoint is a point on a report's chart: a value per series.
type ReportPoint struct {
	Label  string             `json:"label"`
	Values map[string]float64 `json:"values"`
}

// ReportChart summarises a report's rows: bar, line or pie.
type ReportChart struct {
	Type   string        `json:"type"`
	Title  string        `json:"title,omitempty"`
	Series []string      `json:"series"`
	Points []ReportPoint `json:"points"`
}

// ReportStat is a headline number of a report, shown above its chart.
type ReportStat struct {
	Label  string      `json:"label"`
	Value  interface{} `json:"value"`
	Format string      `json:"format,omitempty"`
	// Tone colours the number: healthy, unhealthy, progressing or neutral.
	Tone string `json:"tone,omitempty"`
}

// RunReportRequest is a report's parameters.
type RunReportRequest struct {
	Parameters map[string]interface{} `json:"parameters,omitempty"`
}

// ReportResult is a report run over one project.
type ReportResult struct {
	Report      ReportMeta     `json:"report"`
	Project     string         `json:"project"`
	GeneratedAt time.Time      `json:"generatedAt"`
	Columns     []ReportColumn `json:"columns"`
	Stats       []ReportStat   `json:"stats,omitempty"`
	Rows        []ReportRow    `json:"rows"`
	Chart       *ReportChart   `json:"chart,omitempty"`
}

// GroupMappingResponse is the response body for group mapping configuration
type GroupMappingResponse struct {
	Groups map[string][]GroupProjectRoleBase `json:"groups"`
}

// GroupProjectRoleBase represents a single mapping of a group to a project and role
type GroupProjectRoleBase struct {
	Project string `json:"project"`
	Role    string `json:"role"`
}

// UpdateGroupMappingRequest is the request body for updating group mappings
type UpdateGroupMappingRequest struct {
	Groups map[string][]GroupProjectRoleBase `json:"groups"`
}

// CreateServiceKeyRequest is a service key an admin asks for.
type CreateServiceKeyRequest struct {
	Name  string `json:"name" validate:"checkname"`
	Scope string `json:"scope"`
	// ExpiresAt is when the key stops working; zero is the longest a key may live.
	ExpiresAt time.Time `json:"expiresAt,omitempty"`
	// AllowedFrom is the networks (CIDRs, or single addresses) the key may be
	// used from; empty is any.
	AllowedFrom []string `json:"allowedFrom,omitempty"`
	// Account is the service account a service key acts as; only a service key names one.
	Account string `json:"account,omitempty" optional:"true"`
	// Permissions is the permission sets a personal or service key is held
	// to, such as applications-read or a custom set; the hubs-* sets only on a
	// Global Portal. Old names such as applications:read name their sets. A
	// portal key names none.
	Permissions []string `json:"permissions,omitempty" optional:"true"`
	// Rules is a personal or service key's own rules, held to as one more set.
	// A personal or service key names at least one set or rule.
	Rules []PermissionRule `json:"rules,omitempty" optional:"true"`
	// HubLabels limits a personal or service key to a portal's hubs carrying
	// all of these key=value labels; empty is every hub.
	HubLabels []string `json:"hubLabels,omitempty" optional:"true"`
}

// CreateServiceKeyResponse carries the key itself, the only time it is shown.
type CreateServiceKeyResponse struct {
	ServiceKeyBase
	Key string `json:"key"`
}

// ServiceKeyBase is a service key without its secret.
type ServiceKeyBase struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Scope        string    `json:"scope"`
	Creator      string    `json:"creator"`
	CreateTime   time.Time `json:"createTime"`
	ExpiresAt    time.Time `json:"expiresAt,omitempty"`
	LastUsedAt   time.Time `json:"lastUsedAt,omitempty"`
	LastUsedFrom string    `json:"lastUsedFrom,omitempty"`
	AllowedFrom  []string  `json:"allowedFrom,omitempty"`
	// Account is the service account a service key acts as.
	Account string `json:"account,omitempty"`
	// Permissions is the permission sets a personal or service key is held to.
	Permissions []string `json:"permissions,omitempty"`
	// Rules is a personal or service key's own rules, held to as one more set.
	Rules []PermissionRule `json:"rules,omitempty"`
	// HubLabels limits a personal or service key to a portal's hubs carrying all of these key=value labels.
	HubLabels []string `json:"hubLabels,omitempty"`
}

// TokenIntegration is a provider whose tokens machines sign in with, and the
// rules saying which tokens act as which service account.
type TokenIntegration struct {
	Name  string `json:"name" validate:"checkname"`
	Alias string `json:"alias,omitempty" optional:"true"`
	// Type is okta, github, kubernetes or oidc.
	Type string `json:"type"`
	// Issuer is the tokens' iss, and Audience what their aud must hold.
	Issuer   string `json:"issuer"`
	Audience string `json:"audience"`
	// JWKSURL is where the signing keys are, when not found by OIDC discovery at Issuer.
	JWKSURL string `json:"jwksURL,omitempty" optional:"true"`
	// CABundle is the PEM CA to trust when fetching keys.
	CABundle string `json:"caBundle,omitempty" optional:"true"`
	Disabled bool   `json:"disabled,omitempty" optional:"true"`
	// Installed is an integration the install declares, changed only there.
	Installed bool `json:"installed,omitempty" optional:"true"`
	// Rules are checked in order; the first whose claims all match wins.
	Rules      []TokenRule `json:"rules,omitempty" optional:"true"`
	CreateTime time.Time   `json:"createTime,omitempty" optional:"true"`
	LastUsedAt time.Time   `json:"lastUsedAt,omitempty" optional:"true"`
	// LastUsedBy is the subject of the last token signed in with.
	LastUsedBy string `json:"lastUsedBy,omitempty" optional:"true"`
}

// TokenRule is which tokens act as a service account, and what they may do.
type TokenRule struct {
	ID     string       `json:"id,omitempty" optional:"true"`
	Claims []ClaimMatch `json:"claims"`
	// Account is the service account a matching token acts as.
	Account string `json:"account"`
	// Permissions, Rules and HubLabels are as on a service access key.
	Permissions []string         `json:"permissions"`
	Rules       []PermissionRule `json:"rules,omitempty" optional:"true"`
	HubLabels   []string         `json:"hubLabels,omitempty" optional:"true"`
}

// ClaimMatch is one claim a token must carry for a rule to match: by equals,
// prefix, or (where switched on) glob.
type ClaimMatch struct {
	Claim string `json:"claim"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// ListTokenIntegrationsResponse is every token integration.
type ListTokenIntegrationsResponse struct {
	Integrations []TokenIntegration `json:"integrations"`
}

// TestTokenRequest is a token to check against the integrations, signing nothing in.
type TestTokenRequest struct {
	Token string `json:"token"`
}

// TokenTestResult is what a token would sign in as, or why it would not.
type TokenTestResult struct {
	Integration string `json:"integration,omitempty"`
	Verified    bool   `json:"verified"`
	// Problem is why the token would be refused; empty if it would sign in.
	Problem string `json:"problem,omitempty"`
	// Rule is the matching rule, counted from 1 as listed; 0 is none.
	Rule        int                    `json:"rule,omitempty"`
	Account     string                 `json:"account,omitempty"`
	Permissions []string               `json:"permissions,omitempty"`
	Rules       []PermissionRule       `json:"rules,omitempty"`
	HubLabels   []string               `json:"hubLabels,omitempty"`
	Claims      map[string]interface{} `json:"claims,omitempty"`
}

// MachineAccess is how machines may sign in to this VelaUX.
type MachineAccess struct {
	// PersonalKeysOff and ServiceKeysOff refuse personal and service access
	// keys, made or used.
	PersonalKeysOff bool `json:"personalKeysOff"`
	ServiceKeysOff  bool `json:"serviceKeysOff"`
	// Globs lets token rules match a claim by glob pattern.
	Globs bool `json:"globs"`
	// ReadOnlyUsers and ReadOnlyGroups are whose personal and service keys
	// may only read.
	ReadOnlyUsers  []string `json:"readOnlyUsers"`
	ReadOnlyGroups []string `json:"readOnlyGroups"`
}

// CreateJoinTokenResponse is a join token, shown this once.
type CreateJoinTokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// JoinHubRequest is a hub adding itself to a portal with a join token.
type JoinHubRequest struct {
	Token    string            `json:"token"`
	Name     string            `json:"name" validate:"checkname"`
	Alias    string            `json:"alias,omitempty" optional:"true"`
	Labels   map[string]string `json:"labels,omitempty" optional:"true"`
	URL      string            `json:"url"`
	Key      string            `json:"key"`
	CABundle string            `json:"caBundle,omitempty" optional:"true"`
}

// PortalTrust is how a hub tells who a portal is calling for.
type PortalTrust struct {
	// Issuer is the login provider whose ID tokens the hub accepts.
	Issuer string `json:"issuer,omitempty" optional:"true"`
	// Audience is the client ID those tokens are issued to: the portal's.
	Audience string `json:"audience,omitempty" optional:"true"`
	// PortalKey is the portal's Ed25519 public key, base64, for its local users.
	PortalKey string `json:"portalKey,omitempty" optional:"true"`
	// AllowNames lets a portal name a user without proving who they are.
	AllowNames bool `json:"allowNames,omitempty" optional:"true"`
	// PortalRoles is which platform roles the hub takes on the portal's own
	// word: empty for none, view for roles that only view definitions,
	// clusters, targets, addons and projects, or all.
	PortalRoles string `json:"portalRoles,omitempty" optional:"true"`
	// PortalProjectRoles is which project roles the hub takes from the
	// portal's groups: empty for none, view for roles that only list and
	// view, or all. Roles from groups the IdP signed are taken whole.
	PortalProjectRoles string `json:"portalProjectRoles,omitempty" optional:"true"`
	// JobIssuers are the CI providers whose job tokens the hub checks itself,
	// for jobs the portal signs in.
	JobIssuers []JobIssuer `json:"jobIssuers,omitempty" optional:"true"`
	// JobAccounts are the service accounts the portal may say such a job acts as.
	JobAccounts []string `json:"jobAccounts,omitempty" optional:"true"`
	// AllowedConnectors are the portal's sign-in connectors whose users the
	// hub takes, such as okta-eu, and "local" for the portal's own password
	// users. Empty takes any. Service accounts and CI jobs are not affected.
	AllowedConnectors []string `json:"allowedConnectors,omitempty" optional:"true"`
	// ConnectorsSetByInstall is AllowedConnectors set by the install, not changeable here.
	ConnectorsSetByInstall bool `json:"connectorsSetByInstall,omitempty" optional:"true"`
	// RequiredGroups are the login provider groups, one of which a person
	// the portal signs in must be in for the hub to take them. Empty takes
	// anyone. The portal's own password users carry no groups; service
	// accounts and CI jobs are not affected.
	RequiredGroups []string `json:"requiredGroups,omitempty" optional:"true"`
	// GroupsSetByInstall is RequiredGroups set by the install, not changeable here.
	GroupsSetByInstall bool `json:"groupsSetByInstall,omitempty" optional:"true"`
}

// ApplyDefinitionRequest is a global definition's spec to apply as a whole.
type ApplyDefinitionRequest struct {
	Type string          `json:"type"`
	Spec json.RawMessage `json:"spec"`
	// Release is the portal release applying it, stamped on the definition
	// so a later release can tell whether it has been changed since.
	Release string `json:"release,omitempty" optional:"true"`
}

// How a definition on a hub has drifted from what releases put there.
const (
	// DefinitionDriftUnreleased is a definition no release put on the hub.
	DefinitionDriftUnreleased = "unreleased"
	// DefinitionDriftChanged is a definition changed since the release that put it there.
	DefinitionDriftChanged = "changed"
)

// What applying a definition did, or would do on a dry run.
const (
	DefinitionCreated   = "created"
	DefinitionChanged   = "changed"
	DefinitionUnchanged = "unchanged"
)

// ApplyDefinitionResponse is what applying a definition did, or would do.
type ApplyDefinitionResponse struct {
	Result string `json:"result"`
	// Differs is the dotted spec paths a change replaces.
	Differs []string `json:"differs,omitempty"`
	// Drift is how the definition had drifted from what releases put there,
	// for a release's apply; empty is none.
	Drift string `json:"drift,omitempty"`
	// HeldRelease is the release that last put the definition there.
	HeldRelease string `json:"heldRelease,omitempty"`
}

// StageReleaseRequest is a change to stage on a portal: a whole definition,
// as kubectl would apply it, or an addon or crate version.
type StageReleaseRequest struct {
	// Object is a whole definition to release.
	Object json.RawMessage `json:"object,omitempty" optional:"true"`
	// Install is an addon or crate version to release, in place of Object.
	Install *StageInstall `json:"install,omitempty" optional:"true"`
}

// StageInstall is an addon or crate (kind module) version to release: each
// hub pins it, pulling the version from its own registry of that name.
type StageInstall struct {
	Kind       string          `json:"kind"`
	Name       string          `json:"name"`
	Version    string          `json:"version"`
	Registry   string          `json:"registry"`
	Properties json.RawMessage `json:"properties,omitempty" optional:"true"`
}

// Where a release stands.
const (
	ReleaseStaged   = "staged"
	ReleaseDeployed = "deployed"
	ReleaseDone     = "done"
	ReleaseFailed   = "failed"
	ReleaseStopped  = "stopped"
)

// What blocks a release until acknowledged.
const (
	// ConflictDrift is a hub holding something no release put there, or
	// something changed since.
	ConflictDrift = "drift"
	// ConflictInFlight is another release of the same thing not yet done or stopped.
	ConflictInFlight = "in-flight"
	// ConflictWontApply is a hub that refuses the release when asked.
	ConflictWontApply = "wont-apply"
)

// Release is a change staged on a portal, deployed and promoted along its
// release path a step at a time.
type Release struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Type    string          `json:"type"`
	Name    string          `json:"name"`
	Version string          `json:"version"`
	Spec    json.RawMessage `json:"spec,omitempty"`
	State   string          `json:"state"`
	// Step is the step last deployed or promoted to, -1 while only staged.
	Step       int                 `json:"step"`
	Steps      []ReleaseStepStatus `json:"steps"`
	Conflicts  []ReleaseConflict   `json:"conflicts"`
	StagedBy   string              `json:"stagedBy"`
	Watch      string              `json:"watch,omitempty"`
	CreateTime time.Time           `json:"createTime"`
	UpdateTime time.Time           `json:"updateTime"`
}

// ReleaseStepStatus is a step on the path as the release found it: its hubs
// and how each went, or would go before the step is reached.
type ReleaseStepStatus struct {
	Name   string       `json:"name"`
	Labels []string     `json:"labels"`
	Hubs   []ReleaseHub `json:"hubs"`
}

// ReleaseHub is one hub's part in a release step.
type ReleaseHub struct {
	Hub     string   `json:"hub"`
	Result  string   `json:"result,omitempty"`
	Differs []string `json:"differs,omitempty"`
	Error   string   `json:"error,omitempty"`
	// Applied is set once the release was applied, rather than checked, there.
	Applied bool   `json:"applied,omitempty"`
	By      string `json:"by,omitempty"`
	// Skipped is why the hub is never released to: a KubeVela older than
	// 1.12, or one not known yet.
	Skipped string `json:"skipped,omitempty"`
}

// ReleaseConflict is something that blocks a release until acknowledged.
type ReleaseConflict struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Hub  string `json:"hub,omitempty"`
	// Step is the step it blocks, or -1 for every step.
	Step           int        `json:"step"`
	Detail         string     `json:"detail"`
	AcknowledgedBy string     `json:"acknowledgedBy,omitempty"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
}

// ListReleasesResponse is every release, newest first.
type ListReleasesResponse struct {
	Releases []Release `json:"releases"`
}

// JobIssuer is a CI provider whose job tokens a hub accepts through its portal.
type JobIssuer struct {
	Issuer   string `json:"issuer"`
	Audience string `json:"audience"`
}

// ListServiceKeysResponse is every service key.
type ListServiceKeysResponse struct {
	Keys []ServiceKeyBase `json:"keys"`
	// MaxLifetimeHours is the longest a key made here may live.
	MaxLifetimeHours int `json:"maxLifetimeHours"`
}

// HubBase is a hub a portal serves. Its service key is never returned.
type HubBase struct {
	Name       string            `json:"name"`
	Alias      string            `json:"alias,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	URL        string            `json:"url"`
	CABundle   string            `json:"caBundle,omitempty"`
	CreateTime time.Time         `json:"createTime"`
	UpdateTime time.Time         `json:"updateTime"`
	// Health is the portal's last check of the hub; absent until the first.
	Health *HubHealth `json:"health,omitempty"`
	// KeyExpiresAt is when the portal's key for the hub ends; absent until
	// the portal has asked the hub. The portal replaces it well before then.
	KeyExpiresAt *time.Time `json:"keyExpiresAt,omitempty"`
	// KeyNeverEnds is a key the hub says has no end, made before keys had one.
	KeyNeverEnds bool `json:"keyNeverEnds,omitempty"`
	// TrustIssues are where the hub's portal trust differs from what this
	// portal needs, as last checked; fixed on the hub, by its admin.
	TrustIssues []string `json:"trustIssues,omitempty"`
	// TrustChecked is a hub whose portal trust was read; a hub too old to
	// say is never checked.
	TrustChecked bool `json:"trustChecked,omitempty"`
	// RequiredGroups are the groups, one of which the hub requires of people
	// the portal signs in, as last checked.
	RequiredGroups []string `json:"requiredGroups,omitempty"`
	// Closed is a hub the signed-in user is in none of the required groups
	// of, so cannot enter.
	Closed bool `json:"closed,omitempty"`
}

// HubHealth is what a portal last saw of a hub, from the hub's system info.
type HubHealth struct {
	Reachable bool      `json:"reachable"`
	CheckedAt time.Time `json:"checkedAt"`
	// LastSeen is when the hub last answered, kept while it is down.
	LastSeen        *time.Time `json:"lastSeen,omitempty"`
	KubeVelaVersion string     `json:"kubeVelaVersion,omitempty"`
	Error           string     `json:"error,omitempty"`
}

// CreateHubRequest adds a hub, with a service key minted on that hub.
type CreateHubRequest struct {
	Name     string            `json:"name" validate:"checkname"`
	Alias    string            `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Labels   map[string]string `json:"labels,omitempty" optional:"true"`
	URL      string            `json:"url"`
	CABundle string            `json:"caBundle,omitempty" optional:"true"`
	Key      string            `json:"key"`
}

// UpdateHubRequest changes a hub. An empty key keeps the one it has.
type UpdateHubRequest struct {
	Alias    string            `json:"alias,omitempty" validate:"checkalias" optional:"true"`
	Labels   map[string]string `json:"labels,omitempty" optional:"true"`
	URL      string            `json:"url"`
	CABundle string            `json:"caBundle,omitempty" optional:"true"`
	Key      string            `json:"key,omitempty" optional:"true"`
}

// HubSettings is how a portal lays out its hubs.
type HubSettings struct {
	// GroupBy is the label key the hub picker and filters group hubs by; empty groups none.
	GroupBy string `json:"groupBy"`
	// ReleasePath is the steps a release is deployed and promoted through, set
	// on its own with PUT /hub_settings/release_path.
	ReleasePath []ReleaseStep `json:"releasePath,omitempty" optional:"true"`
}

// ReleaseStep is a step on a portal's release path: the hubs carrying every
// one of its labels, key=value, that no earlier step took.
type ReleaseStep struct {
	Name   string   `json:"name"`
	Labels []string `json:"labels"`
}

// ReleasePathRequest is a portal's whole release path, in order.
type ReleasePathRequest struct {
	Steps []ReleaseStep `json:"steps"`
}

// ListHubsResponse is every hub a portal serves.
type ListHubsResponse struct {
	Hubs []HubBase `json:"hubs"`
}

// AllHubsApplicationsResponse is every hub's applications, read as the signed-in user.
type AllHubsApplicationsResponse struct {
	Hubs         []HubPart        `json:"hubs"`
	Applications []HubApplication `json:"applications"`
	// Page is where this page sits among every match, when one was asked for.
	Page *HubPageInfo `json:"page,omitempty"`
}

// HubPageInfo is one page of a read across hubs among everything matching.
type HubPageInfo struct {
	// Total is how many match, across the hubs that have answered.
	Total int `json:"total"`
	// Next is the cursor for the page after this one; empty on the last.
	Next string `json:"next,omitempty"`
	// Health counts the applications matching in each health, and all of
	// them, before the health filter.
	Health map[string]int `json:"health,omitempty"`
	// Labels are the applications' own labels (key=value) to filter by,
	// before the label filter.
	Labels []string `json:"labels,omitempty"`
}

// HubPart is one hub's part of a read across hubs: how many it gave, and why not all.
type HubPart struct {
	Name   string            `json:"name"`
	Alias  string            `json:"alias,omitempty"`
	Labels map[string]string `json:"labels,omitempty"`
	// KubeVelaVersion is what the hub last reported in its health check.
	KubeVelaVersion string `json:"kubeVelaVersion,omitempty"`
	// Count is how many items the hub gave.
	Count int    `json:"count"`
	Error string `json:"error,omitempty"`
	// ReadAt is when the hub gave this answer; the portal reuses recent answers.
	ReadAt *time.Time `json:"readAt,omitempty"`
	// Pending is a hub still being read when the page was answered; its
	// answer is kept for the next page.
	Pending bool `json:"pending,omitempty"`
}

// HubApplication is an application on one hub, with the clusters behind each env it runs in.
type HubApplication struct {
	Hub         string              `json:"hub"`
	HubAlias    string              `json:"hubAlias,omitempty"`
	Application *ApplicationBase    `json:"application"`
	EnvClusters map[string][]string `json:"envClusters,omitempty"`
}

// AllHubsListResponse is one list read from every hub, as the signed-in user.
type AllHubsListResponse struct {
	Hubs  []HubPart `json:"hubs"`
	Items []HubItem `json:"items"`
	// Groups is each name once, with the versions hubs hold, for a page grouped by name.
	Groups []HubGroup `json:"groups,omitempty"`
	// Page is where this page sits among every match, when one was asked for.
	Page *HubPageInfo `json:"page,omitempty"`
}

// HubGroup is one name across hubs: the item as the hubs holding its first
// version give it, with what tells versions apart left out, and each version.
type HubGroup struct {
	Name     string          `json:"name"`
	Item     json.RawMessage `json:"item"`
	Versions []HubVersion    `json:"versions"`
}

// HubVersion is one version of a name and the hubs holding it. Differs is
// where it differs from the first version, which most hubs hold.
type HubVersion struct {
	ID      string   `json:"id"`
	Hubs    []string `json:"hubs"`
	Differs []string `json:"differs,omitempty"`
}

// HubVersionSpec is what one version of a name holds, and the hubs holding it.
type HubVersionSpec struct {
	ID   string          `json:"id"`
	Hubs []string        `json:"hubs"`
	Spec json.RawMessage `json:"spec"`
}

// HubItem is one item as its hub gave it.
type HubItem struct {
	Hub  string          `json:"hub"`
	Item json.RawMessage `json:"item"`
}

// ArtifactRegistry is an OCI registry a portal watches for new versions.
// Its credentials are never shown.
type ArtifactRegistry struct {
	Name           string    `json:"name"`
	URL            string    `json:"url"`
	PlainHTTP      bool      `json:"plainHTTP,omitempty"`
	Insecure       bool      `json:"insecure,omitempty"`
	HasCredentials bool      `json:"hasCredentials"`
	CreateTime     time.Time `json:"createTime"`
	UpdateTime     time.Time `json:"updateTime"`
}

// CreateArtifactRegistryRequest adds a registry. URL is oci://host[/path].
type CreateArtifactRegistryRequest struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Username  string `json:"username,omitempty" optional:"true"`
	Password  string `json:"password,omitempty" optional:"true"`
	PlainHTTP bool   `json:"plainHTTP,omitempty" optional:"true"`
	Insecure  bool   `json:"insecure,omitempty" optional:"true"`
}

// UpdateArtifactRegistryRequest changes a registry. An empty password keeps
// the credentials kept; ClearCredentials removes them.
type UpdateArtifactRegistryRequest struct {
	URL              string `json:"url"`
	Username         string `json:"username,omitempty" optional:"true"`
	Password         string `json:"password,omitempty" optional:"true"`
	ClearCredentials bool   `json:"clearCredentials,omitempty" optional:"true"`
	PlainHTTP        bool   `json:"plainHTTP,omitempty" optional:"true"`
	Insecure         bool   `json:"insecure,omitempty" optional:"true"`
}

// ListArtifactRegistriesResponse is every registry, by name.
type ListArtifactRegistriesResponse struct {
	Registries []ArtifactRegistry `json:"registries"`
}

// ApplyInstallRequest pins an addon or module, as a release does, to a version
// from one of the hub's own registries, with properties passed to an addon.
type ApplyInstallRequest struct {
	Version    string          `json:"version"`
	Registry   string          `json:"registry"`
	Properties json.RawMessage `json:"properties,omitempty" optional:"true"`
	// Release is the portal release applying it, stamped on what it applies.
	Release string `json:"release,omitempty" optional:"true"`
}

// ReleaseWatch watches an OCI repository on one of the portal's registries
// and stages a release of each new version of an addon or crate.
type ReleaseWatch struct {
	Name     string `json:"name"`
	Registry string `json:"registry"`
	// Repository is below the registry's path; the artifact's name unless set.
	Repository string `json:"repository"`
	// Kind is addon or module (a crate).
	Kind     string `json:"kind"`
	Artifact string `json:"artifact"`
	// Range narrows the versions staged, as a semver constraint like ^1.4.
	Range string `json:"range,omitempty"`
	// HubRegistry is the registry each hub pulls the version from, by name.
	HubRegistry string          `json:"hubRegistry"`
	Properties  json.RawMessage `json:"properties,omitempty"`
	// RunAs is the service account the watch stages releases as.
	RunAs           string     `json:"runAs"`
	IntervalSeconds int        `json:"intervalSeconds"`
	LastVersion     string     `json:"lastVersion,omitempty"`
	LastRelease     string     `json:"lastRelease,omitempty"`
	LastChecked     *time.Time `json:"lastChecked,omitempty"`
	LastError       string     `json:"lastError,omitempty"`
	CreateTime      time.Time  `json:"createTime"`
	UpdateTime      time.Time  `json:"updateTime"`
}

// CreateReleaseWatchRequest adds a release watch.
type CreateReleaseWatchRequest struct {
	Name            string          `json:"name"`
	Registry        string          `json:"registry"`
	Repository      string          `json:"repository,omitempty" optional:"true"`
	Kind            string          `json:"kind"`
	Artifact        string          `json:"artifact"`
	Range           string          `json:"range,omitempty" optional:"true"`
	HubRegistry     string          `json:"hubRegistry"`
	Properties      json.RawMessage `json:"properties,omitempty" optional:"true"`
	RunAs           string          `json:"runAs"`
	IntervalSeconds int             `json:"intervalSeconds,omitempty" optional:"true"`
}

// ListReleaseWatchesResponse is every release watch, by name.
type ListReleaseWatchesResponse struct {
	Watches []ReleaseWatch `json:"watches"`
}

// StageWatchedVersionRequest stages one version a watch sees, by hand.
type StageWatchedVersionRequest struct {
	Version string `json:"version"`
}

// PermissionRule allows or denies actions on resources. A resource names the
// project a set is granted in as {projectName}.
type PermissionRule struct {
	Resources []string `json:"resources"`
	Actions   []string `json:"actions"`
	// Effect is Allow or Deny; empty is Allow.
	Effect string `json:"effect,omitempty" validate:"omitempty,oneof=Allow Deny"`
}

// PermissionSet is a named set of permission rules, defined once and granted
// in one project or in every project.
type PermissionSet struct {
	Name        string           `json:"name"`
	Alias       string           `json:"alias,omitempty"`
	Description string           `json:"description,omitempty"`
	BuiltIn     bool             `json:"builtIn,omitempty"`
	Rules       []PermissionRule `json:"rules"`
	// Grants is how many grants name the set.
	Grants     int       `json:"grants"`
	CreateTime time.Time `json:"createTime"`
	UpdateTime time.Time `json:"updateTime"`
}

// PermissionSetRequest creates or replaces a permission set.
type PermissionSetRequest struct {
	Name        string           `json:"name" validate:"checkname"`
	Alias       string           `json:"alias,omitempty" optional:"true"`
	Description string           `json:"description,omitempty" optional:"true"`
	Rules       []PermissionRule `json:"rules"`
}

// ListPermissionSetsResponse lists permission sets.
type ListPermissionSetsResponse struct {
	PermissionSets []*PermissionSet `json:"permissionSets"`
}

// GrantSubject is who a permission set is granted to: a user, an IdP group
// or a service account.
type GrantSubject struct {
	Kind string `json:"kind" validate:"oneof=user group serviceAccount"`
	Name string `json:"name" validate:"required"`
}

// PermissionSetGrant gives a set to a subject in a project, or in every
// project (*).
type PermissionSetGrant struct {
	ID         string       `json:"id"`
	Set        string       `json:"set"`
	Subject    GrantSubject `json:"subject"`
	Project    string       `json:"project"`
	Creator    string       `json:"creator,omitempty"`
	CreateTime time.Time    `json:"createTime"`
}

// CreateGrantRequest grants a set to a subject; the project is the request's
// project query parameter.
type CreateGrantRequest struct {
	Subject GrantSubject `json:"subject"`
}

// ListGrantsResponse lists grants.
type ListGrantsResponse struct {
	Grants []*PermissionSetGrant `json:"grants"`
}

// PermissionAction is a resource and the actions routes check on it. Implies
// lists, for an action, the actions it also allows.
type PermissionAction struct {
	Resource string              `json:"resource"`
	Actions  []string            `json:"actions"`
	Implies  map[string][]string `json:"implies,omitempty"`
}

// ListPermissionActionsResponse lists every resource and action a rule can name.
type ListPermissionActionsResponse struct {
	Resources []PermissionAction `json:"resources"`
}

// PermissionSource is a role or permission set that applies to a subject, and
// how: platform or project for a role; direct, or group:<name>, for a set.
type PermissionSource struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Via     string `json:"via"`
	Project string `json:"project,omitempty"`
}

// EffectivePermissions is what applies to a subject in a project: each role
// and set, and the rules they add up to.
type EffectivePermissions struct {
	Subject GrantSubject       `json:"subject"`
	Project string             `json:"project,omitempty"`
	From    []PermissionSource `json:"from"`
	Rules   []PermissionRule   `json:"rules"`
	// Account is the user a key acts as, when the subject is a key.
	Account string `json:"account,omitempty"`
	// KeySets is the permission sets a key is held to: a call is allowed
	// where Rules allow it and one of these, or KeyRules, taken alone, does too.
	KeySets []KeySetRules `json:"keySets,omitempty"`
	// KeyRules is a key's own rules, held to as one more set.
	KeyRules []PermissionRule `json:"keyRules,omitempty"`
}

// KeySetRules is a permission set a key is held to, with its rules in every
// project; Missing is a set deleted since, which allows nothing.
type KeySetRules struct {
	Name    string           `json:"name"`
	Rules   []PermissionRule `json:"rules,omitempty"`
	Missing bool             `json:"missing,omitempty"`
}

// StaleProjectAccess is a project group still named in a RoleBinding after its project was deleted
type StaleProjectAccess struct {
	Namespace string `json:"namespace"`
	Binding   string `json:"binding"`
	Project   string `json:"project"`
	Role      string `json:"role,omitempty"`
}

// ListStaleProjectAccessResponse lists the access left behind by deleted projects
type ListStaleProjectAccessResponse struct {
	Items []StaleProjectAccess `json:"items"`
}

// CreateScimSecretRequest is a SCIM secret an admin asks for.
type CreateScimSecretRequest struct {
	// ExpiresAt is when the secret stops working; zero is never.
	ExpiresAt time.Time `json:"expiresAt,omitempty" optional:"true"`
}

// ScimSecretBase is a SCIM secret without the secret itself.
type ScimSecretBase struct {
	ID           string    `json:"id"`
	Creator      string    `json:"creator"`
	CreateTime   time.Time `json:"createTime"`
	ExpiresAt    time.Time `json:"expiresAt,omitempty"`
	LastUsedAt   time.Time `json:"lastUsedAt,omitempty"`
	LastUsedFrom string    `json:"lastUsedFrom,omitempty"`
}

// CreateScimSecretResponse carries the secret itself, the only time it is shown.
type CreateScimSecretResponse struct {
	ScimSecretBase
	Secret string `json:"secret"`
}

// ListScimSecretsResponse is every SCIM secret, newest first.
type ListScimSecretsResponse struct {
	Secrets []ScimSecretBase `json:"secrets"`
	// BehindPortal is a hub that takes people and groups from its Global
	// Portal, so its identity provider provisions the portal instead.
	BehindPortal bool `json:"behindPortal,omitempty"`
}
