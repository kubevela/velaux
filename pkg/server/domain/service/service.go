/*
Copyright 2022 The KubeVela Authors.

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
	"math/rand"
	"time"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/config"
)

// needInitData register the service that need to init data
var needInitData []DataInit

// InitServiceBean init all service instance
func InitServiceBean(c config.Config) []interface{} {
	if c.DexConfigSecret != "" {
		DexConfigSecret = c.DexConfigSecret
	}
	clusterService := NewClusterService()
	rbacService := NewRBACService()
	projectService := NewProjectService()
	envService := NewEnvService()
	targetService := NewTargetService()
	workflowService := NewWorkflowService()
	oamApplicationService := NewOAMApplicationService()
	definitionService := NewDefinitionService()
	addonService := NewAddonService(c.AddonCacheTime)
	envBindingService := NewEnvBindingService()
	portalTrustService := NewPortalTrustService(c.PortalAllowedConnectors, c.PortalRequiredGroups)
	// A portal keeps its signing key and Dex connectors beside its other
	// Secrets, in its datastore namespace, so it needs no read of Secrets in
	// vela-system it cannot name.
	secretNamespace := ""
	if c.Mode == config.ModePortal {
		secretNamespace = c.Datastore.Database
	}
	systemInfoService := NewSystemInfoService(c.LoginMode(), c.PublicURL, secretNamespace)
	helmService := NewHelmService()
	userService := NewUserService(c.InitAdminSecret, c.LoginMode())
	authenticationService := NewAuthenticationService()
	configService := NewConfigService()
	applicationService := NewApplicationService()
	webhookService := NewWebhookService()
	pipelineService := NewPipelineService(c.WorkflowVersion)
	pipelineRunService := NewPipelineRunService()
	contextService := NewContextService()
	pluginService := NewPluginService(c.PluginConfig)
	velaQLService := NewVelaQLService()
	expressionService := NewExpressionService(c.EnableCelExpressions)
	reportService := NewReportService()
	groupMappingService := NewGroupMappingService(c.RBACConfigMap, c.PlatformRolesConfigMap)
	permissionSetService := NewPermissionSetService()
	needInitData = []DataInit{pluginService, clusterService, rbacService, targetService, projectService.(DataInit), envService.(DataInit), systemInfoService, addonService, reportService.(DataInit), groupMappingService, userService.(DataInit), portalTrustService.(DataInit), permissionSetService.(DataInit), authenticationService.(DataInit)}
	if c.Mode == config.ModePortal {
		// A portal has no KubeVela behind it: only its own roles and system info.
		needInitData = []DataInit{rbacService, systemInfoService, userService.(DataInit), permissionSetService.(DataInit), authenticationService.(DataInit)}
		userService.(*userServiceImpl).Portal = true
		rbacService.(*rbacServiceImpl).Portal = true
	}
	return []interface{}{
		clusterService, rbacService, projectService, envService, targetService, workflowService, oamApplicationService, definitionService, addonService, envBindingService, systemInfoService, helmService, userService,
		authenticationService, configService, applicationService, webhookService, pipelineService, pipelineRunService,
		contextService, NewImageService(), NewCloudShellService(), pluginService, velaQLService, expressionService, NewCustomisationService(c.CustomisationConfigMap), reportService,
		NewPackageService(), NewDefKitService(), NewSharedWorkflowService(), groupMappingService, NewServiceKeyService(c.ServiceKeyLifetime, c.Mode == config.ModePortal), NewScimSecretService(), NewScimService(), NewHubService(c.Datastore.Database, c.HubKeyRenewAt), NewAllHubsService(int64(c.AllHubsCacheMB) << 20), NewReleaseService(), NewArtifactRegistryService(c.Datastore.Database), NewReleaseInstallService(), NewReleaseWatchService(), portalTrustService, NewMachineAccessService(), NewTokenIntegrationService(c.Mode == config.ModePortal), NewPortalIdentityService(c.Datastore.Database, c.Mode == config.ModePortal), permissionSetService,
	}
}

// DataInit the service set that needs init data
type DataInit interface {
	Init(ctx context.Context) error
}

// InitData writes what each service needs in the store before serving.
func InitData(ctx context.Context) error {
	return initData(ctx, needInitData, initAttempts, initBackoff)
}

// initAttempts is how often the init is tried. Each init writes what it wants
// whoever wrote before, so an init that failed because another replica
// starting at the same moment wrote the same record succeeds when run again.
const initAttempts = 5

// initBackoff is the wait before attempt n+1: growing, and jittered so that
// replicas that clashed once do not clash again.
func initBackoff(n int) time.Duration {
	return time.Duration(n)*time.Second + time.Duration(rand.Intn(1000))*time.Millisecond // #nosec G404 -- jitter only
}

func initData(ctx context.Context, inits []DataInit, attempts int, backoff func(int) time.Duration) error {
	var err error
	for n := 1; n <= attempts; n++ {
		if err = initOnce(ctx, inits); err == nil {
			return nil
		}
		if n < attempts {
			klog.Warningf("init attempt %d of %d failed, trying again: %s", n, attempts, err.Error())
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff(n)):
			}
		}
	}
	return err
}

func initOnce(ctx context.Context, inits []DataInit) error {
	for _, init := range inits {
		if err := init.Init(ctx); err != nil {
			return fmt.Errorf("database init failure %w", err)
		}
	}
	return nil
}
