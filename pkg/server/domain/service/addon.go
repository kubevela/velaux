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
	"sort"
	"strings"
	"sync"
	"time"

	errors3 "github.com/pkg/errors"
	v1 "k8s.io/api/core/v1"
	errors2 "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8syaml "k8s.io/apimachinery/pkg/runtime/serializer/yaml"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	common2 "github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/oam-dev/kubevela/pkg/config"
	"github.com/oam-dev/kubevela/pkg/definition"
	"github.com/oam-dev/kubevela/pkg/multicluster"
	"github.com/oam-dev/kubevela/pkg/oam"
	velautils "github.com/oam-dev/kubevela/pkg/utils"
	addonutil "github.com/oam-dev/kubevela/pkg/utils/addon"
	"github.com/oam-dev/kubevela/pkg/utils/apply"
	velaerr "github.com/oam-dev/kubevela/pkg/utils/errors"
	"github.com/oam-dev/kubevela/pkg/utils/schema"

	"github.com/kubevela/velaux/pkg/server/infrastructure/clients"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	apiutils "github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// AddonService handle CRUD and installation of addons
type AddonService interface {
	GetAddonRegistry(ctx context.Context, name string) (*apis.AddonRegistry, error)
	CreateAddonRegistry(ctx context.Context, req apis.CreateAddonRegistryRequest) (*apis.AddonRegistry, error)
	DeleteAddonRegistry(ctx context.Context, name string) error
	UpdateAddonRegistry(ctx context.Context, name string, req apis.UpdateAddonRegistryRequest) (*apis.AddonRegistry, error)
	ListAddonRegistries(ctx context.Context) ([]*apis.AddonRegistry, error)
	ListAddons(ctx context.Context, registry, query string) ([]*apis.DetailAddonResponse, error)
	StatusAddon(ctx context.Context, name string) (*apis.AddonStatusResponse, error)
	GetAddon(ctx context.Context, name string, registry string, version string) (*apis.DetailAddonResponse, error)
	EnableAddon(ctx context.Context, name string, args apis.EnableAddonRequest) error
	PlanAddon(ctx context.Context, name string, args apis.EnableAddonRequest) (*apis.AddonPlanResponse, error)
	DisableAddon(ctx context.Context, name string, force bool) error
	ListEnabledAddon(ctx context.Context) ([]*apis.AddonBaseStatus, error)
	UpdateAddon(ctx context.Context, name string, args apis.EnableAddonRequest) error
	ListAddonConfigTemplates(ctx context.Context, name, registry, version string) ([]*apis.AddonConfigTemplate, error)
	CreateAddonCredential(ctx context.Context, name string, req apis.CreateAddonCredentialRequest) (*apis.AddonCredential, error)
	Init(ctx context.Context) error
}

// AddonImpl2AddonRes convert pkgaddon.UIData to the type apiserver need
func AddonImpl2AddonRes(impl *pkgaddon.UIData, config *rest.Config) (*apis.DetailAddonResponse, error) {
	var defs []*apis.AddonDefinition
	for _, def := range impl.Definitions {
		obj := &unstructured.Unstructured{}
		dec := k8syaml.NewDecodingSerializer(unstructured.UnstructuredJSONScheme)
		_, _, err := dec.Decode([]byte(def.Data), nil, obj)
		if err != nil {
			return nil, fmt.Errorf("convert %s file content to definition fail", def.Name)
		}
		defs = append(defs, &apis.AddonDefinition{
			Name:        apiutils.TypeOfDefinition(obj),
			DefType:     obj.GetKind(),
			Description: obj.GetAnnotations()["definition.oam.dev/description"],
		})
	}

	for _, cueDef := range impl.CUEDefinitions {
		def := definition.Definition{Unstructured: unstructured.Unstructured{}}
		err := def.FromCUEString(cueDef.Data, config)
		if err != nil {
			return nil, errors3.Wrapf(err, "fail to render definition: %s in cue's format", cueDef.Name)
		}
		defs = append(defs, &apis.AddonDefinition{
			Name:        apiutils.TypeOfDefinition(&def.Unstructured),
			DefType:     def.GetKind(),
			Description: def.GetAnnotations()["definition.oam.dev/description"],
		})
	}

	if impl.DeployTo != nil && impl.DeployTo.LegacyRuntimeCluster != impl.DeployTo.RuntimeCluster {
		impl.DeployTo.LegacyRuntimeCluster = impl.DeployTo.LegacyRuntimeCluster || impl.DeployTo.RuntimeCluster
		impl.DeployTo.RuntimeCluster = impl.DeployTo.LegacyRuntimeCluster || impl.DeployTo.RuntimeCluster
	}
	return &apis.DetailAddonResponse{
		Meta:              impl.Meta,
		APISchema:         impl.APISchema,
		UISchema:          impl.UISchema,
		Detail:            impl.Detail,
		Definitions:       defs,
		RegistryName:      impl.RegistryName,
		AvailableVersions: impl.AvailableVersions,
		Conditions:        impl.Conditions,
	}, nil
}

// NewAddonService returns an addon service
func NewAddonService(cacheTime time.Duration) AddonService {
	dc, err := clients.GetDiscoveryClient()
	if err != nil {
		panic(err)
	}

	return &addonServiceImpl{
		cacheTime:       cacheTime,
		mutex:           new(sync.RWMutex),
		discoveryClient: dc,
	}
}

type addonServiceImpl struct {
	cacheTime          time.Duration
	addonRegistryCache *pkgaddon.Cache
	RegistryDS         pkgaddon.RegistryDataStore `inject:"registryDatastore"`
	KubeClient         client.Client              `inject:"kubeClient"`
	KubeConfig         *rest.Config               `inject:"kubeConfig"`
	Apply              apply.Applicator           `inject:"apply"`
	ConfigFactory      config.Factory             `inject:"configFactory"`
	discoveryClient    *discovery.DiscoveryClient
	mutex              *sync.RWMutex
}

func (u *addonServiceImpl) Init(ctx context.Context) error {
	cache := pkgaddon.NewCache(u.RegistryDS)
	// TODO(@wonderflow): it's better to add a close channel here, but it should be fine as it's only invoke once in APIServer.
	go cache.DiscoverAndRefreshLoop(ctx, u.cacheTime)
	u.addonRegistryCache = cache
	return nil
}

// GetAddon will get addon information
func (u *addonServiceImpl) GetAddon(ctx context.Context, name string, registry string, version string) (*apis.DetailAddonResponse, error) {
	addon, from, err := u.registryAddon(ctx, name, registry, version)
	if err != nil {
		return nil, err
	}
	registry = from.Name

	addon.UISchema = renderAddonCustomUISchema(ctx, u.KubeClient, name, addonDefaultUISchema(addon))

	a, err := addonDetail(addon, registry, u.KubeConfig)
	if err != nil {
		return nil, err
	}
	// The definitions an addon's crates ship are read from its package, which
	// the UI data leaves out. A package that does not load leaves them out
	// too, rather than failing the drawer.
	if pkg, err := pkgaddon.LoadInstallPackage(apiutils.AsVelaUXAdmin(ctx), u.KubeClient, from, u.addonRegistryCache, name, addon.Version); err == nil {
		a.Definitions = append(a.Definitions, crateDefinitions(pkg)...)
	} else {
		klog.V(4).Infof("crate definitions of addon %s not listed: %s", velautils.Sanitize(name), velautils.Sanitize(err.Error()))
	}
	return a, nil
}

// registryAddon reads an addon version from the named registry, or from the
// first registry that has it.
func (u *addonServiceImpl) registryAddon(ctx context.Context, name, registry, version string) (*pkgaddon.UIData, pkgaddon.Registry, error) {
	var addon *pkgaddon.UIData
	var from pkgaddon.Registry
	if registry == "" {
		registries, err := u.RegistryDS.ListRegistries(ctx)
		if err != nil {
			return nil, from, err
		}
		for _, r := range registries {
			addon, err = u.addonRegistryCache.GetUIData(r, name, version)
			if err != nil && !errors.Is(err, pkgaddon.ErrNotExist) {
				return nil, from, err
			}
			if addon != nil {
				from = r
				break
			}
		}
	} else {
		addonRegistry, err := u.RegistryDS.GetRegistry(ctx, registry)
		if err != nil {
			return nil, from, err
		}
		addon, err = u.addonRegistryCache.GetUIData(addonRegistry, name, version)
		if err != nil && !errors.Is(err, pkgaddon.ErrNotExist) {
			return nil, from, err
		}
		from = addonRegistry
	}
	if addon == nil {
		return nil, from, bcode.ErrAddonNotExist
	}
	return addon, from, nil
}

// addonDetail is the addon's detail as read from registry.
func addonDetail(addon *pkgaddon.UIData, registry string, config *rest.Config) (*apis.DetailAddonResponse, error) {
	a, err := AddonImpl2AddonRes(addon, config)
	if err != nil {
		return nil, err
	}
	a.RegistryName = registry
	return a, nil
}

// crateDefinitions are the definitions an addon's crates ship, each named in
// full as crate/line/name, which is how an Application writes its type.
func crateDefinitions(pkg *pkgaddon.InstallPackage) []*apis.AddonDefinition {
	if pkg == nil {
		return nil
	}
	var defs []*apis.AddonDefinition
	for _, c := range pkg.InlineCrates {
		for line, l := range c.Lines {
			for _, d := range l.Definitions {
				obj := unstructured.Unstructured{Object: d}
				defs = append(defs, &apis.AddonDefinition{
					Name:        c.Name + "/" + line + "/" + obj.GetName(),
					DefType:     obj.GetKind(),
					Description: obj.GetAnnotations()["definition.oam.dev/description"],
				})
			}
		}
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Name < defs[j].Name })
	return defs
}

func (u *addonServiceImpl) StatusAddon(ctx context.Context, name string) (*apis.AddonStatusResponse, error) {
	// The hub facts are VelaUX's own read, whoever asks for the status.
	admin := apiutils.AsVelaUXAdmin(ctx)
	status, err := pkgaddon.GetAddonStatus(ctx, u.KubeClient, name, pkgaddon.WithRenderDrift(pkgaddon.DriftInputs{
		Hub: pkgaddon.NewCLIHubReader(admin, u.KubeClient, u.KubeConfig),
	}))
	if err != nil {
		return nil, bcode.ErrGetAddonApplication
	}
	var allClusters []apis.NameAlias
	clusters, err := multicluster.ListVirtualClusters(apiutils.AsVelaUXAdmin(ctx), u.KubeClient)
	if err != nil {
		klog.Errorf("err while list all clusters: %v", err)
	}

	for _, c := range clusters {
		allClusters = append(allClusters, apis.NameAlias{Name: c.Name, Alias: c.Name})
	}
	if status.AddonPhase == string(apis.AddonPhaseDisabled) {
		return &apis.AddonStatusResponse{
			AddonBaseStatus: apis.AddonBaseStatus{
				Name:  name,
				Phase: apis.AddonPhase(status.AddonPhase),
			},
			InstalledVersion: status.InstalledVersion,
			AllClusters:      allClusters,
		}, nil
	}

	var app v1beta1.Application
	if err := u.KubeClient.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: addonutil.Addon2AppName(name)}, &app); err != nil && !errors2.IsNotFound(err) {
		return nil, bcode.ErrGetAddonApplication
	}
	res := apis.AddonStatusResponse{
		AddonBaseStatus: apis.AddonBaseStatus{
			Name:      name,
			Phase:     apis.AddonPhase(status.AddonPhase),
			ManagedBy: addonManager(&app),
		},
		InstalledVersion: status.InstalledVersion,
		AppStatus:        *status.AppStatus,
		Clusters:         status.Clusters,
		AllClusters:      allClusters,
		RenderDrift:      status.RenderDrift,
		RenderDriftError: status.RenderDriftError,
	}

	var sec v1.Secret
	err = u.KubeClient.Get(ctx, client.ObjectKey{
		Namespace: types.DefaultKubeVelaNS,
		Name:      addonutil.Addon2SecName(name),
	}, &sec)
	if err != nil && !errors2.IsNotFound(err) {
		return nil, bcode.ErrAddonSecretGet
	} else if errors2.IsNotFound(err) {
		return &res, nil
	}

	res.Args, err = pkgaddon.FetchArgsFromSecret(&sec)
	if err != nil {
		return nil, err
	}

	return &res, nil
}

func (u *addonServiceImpl) ListAddons(ctx context.Context, registry, query string) ([]*apis.DetailAddonResponse, error) {
	var addons []*pkgaddon.UIData
	rs, err := u.RegistryDS.ListRegistries(ctx)
	if err != nil {
		return nil, err
	}

	var gatherErr velaerr.ErrorList

	for _, r := range rs {
		if registry != "" && r.Name != registry {
			continue
		}
		listAddons, err := u.addonRegistryCache.ListUIData(r)
		if err != nil {
			gatherErr = append(gatherErr, err)
			continue
		}
		addons = mergeAddons(addons, listAddons, r.Name)
	}

	addons = visibleAddons(addons)

	if query != "" {
		var filtered []*pkgaddon.UIData
		for i, addon := range addons {
			if strings.Contains(addon.Name, query) || strings.Contains(addon.Description, query) {
				filtered = append(filtered, addons[i])
			}
		}
		addons = filtered
	}
	sort.Slice(addons, func(i, j int) bool {
		return addons[i].Name < addons[j].Name
	})

	for _, addon := range addons {
		// render default ui schema
		addon.UISchema = addonDefaultUISchema(addon)
	}

	var addonResources []*apis.DetailAddonResponse
	for _, a := range addons {
		addonRes, err := AddonImpl2AddonRes(a, u.KubeConfig)
		if err != nil {
			klog.Errorf("err while converting AddonImpl to DetailAddonResponse: %v", err)
			continue
		}
		addonResources = append(addonResources, addonRes)
	}
	if gatherErr.HasError() {
		return addonResources, gatherErr
	}
	return addonResources, nil
}

func (u *addonServiceImpl) DeleteAddonRegistry(ctx context.Context, name string) error {
	return u.RegistryDS.DeleteRegistry(ctx, name)
}

func (u *addonServiceImpl) CreateAddonRegistry(ctx context.Context, req apis.CreateAddonRegistryRequest) (*apis.AddonRegistry, error) {
	r := addonRegistryModelFromCreateAddonRegistryRequest(req)

	err := u.RegistryDS.AddRegistry(ctx, r)
	if err != nil {
		return nil, err
	}

	return convertAddonRegistry(r), nil
}

func convertAddonRegistry(r pkgaddon.Registry) *apis.AddonRegistry {
	return &apis.AddonRegistry{
		Name:   r.Name,
		Git:    r.Git.SafeCopy(),
		Gitee:  r.Gitee.SafeCopy(),
		OSS:    r.OSS,
		Helm:   r.Helm.SafeCopy(),
		Gitlab: r.Gitlab.SafeCopy(),
	}
}

func (u *addonServiceImpl) GetAddonRegistry(ctx context.Context, name string) (*apis.AddonRegistry, error) {
	r, err := u.RegistryDS.GetRegistry(ctx, name)
	if err != nil {
		return nil, err
	}
	return convertAddonRegistry(r), nil
}

func (u addonServiceImpl) UpdateAddonRegistry(ctx context.Context, name string, req apis.UpdateAddonRegistryRequest) (*apis.AddonRegistry, error) {
	r, err := u.RegistryDS.GetRegistry(ctx, name)
	if err != nil {
		return nil, bcode.ErrAddonRegistryNotExist
	}
	keepRegistryCredentials(r, &req)
	switch {
	case req.Git != nil:
		r.Git = req.Git
	case req.Gitee != nil:
		r.Gitee = req.Gitee
	case req.Oss != nil:
		r.OSS = req.Oss
	case req.Helm != nil:
		r.Helm = req.Helm
	case req.Gitlab != nil:
		r.Gitlab = req.Gitlab
	}

	err = u.RegistryDS.UpdateRegistry(ctx, r)
	if err != nil {
		return nil, err
	}

	return convertAddonRegistry(r), nil
}

// keepRegistryCredentials carries a registry's stored credentials into an
// update of the same kind that leaves them empty. The UI never receives them,
// so an edit it saves sends none, and replacing the source would drop them and
// orphan the token's Secret. A credential given in the update replaces the old.
func keepRegistryCredentials(stored pkgaddon.Registry, req *apis.UpdateAddonRegistryRequest) {
	keep := func(update *string, current string) {
		if *update == "" {
			*update = current
		}
	}
	switch {
	case req.Git != nil && stored.Git != nil:
		keep(&req.Git.Token, stored.Git.Token)
	case req.Gitee != nil && stored.Gitee != nil:
		keep(&req.Gitee.Token, stored.Gitee.Token)
	case req.Gitlab != nil && stored.Gitlab != nil:
		keep(&req.Gitlab.Token, stored.Gitlab.Token)
	case req.Helm != nil && stored.Helm != nil:
		keep(&req.Helm.Username, stored.Helm.Username)
		keep(&req.Helm.Password, stored.Helm.Password)
		keep(&req.Helm.Token, stored.Helm.Token)
	}
}

func (u *addonServiceImpl) ListAddonRegistries(ctx context.Context) ([]*apis.AddonRegistry, error) {

	var list []*apis.AddonRegistry
	registries, err := u.RegistryDS.ListRegistries(ctx)
	if err != nil {
		// the storage configmap still not exist, don't return error add registry will create the configmap
		if errors2.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	for _, registry := range registries {
		r := convertAddonRegistry(registry)
		list = append(list, r)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].Name < list[j].Name
	})
	return list, nil
}

func (u *addonServiceImpl) EnableAddon(ctx context.Context, name string, args apis.EnableAddonRequest) error {
	if err := u.checkAddonUnmanaged(ctx, name); err != nil {
		return err
	}
	var err error
	registries, err := u.RegistryDS.ListRegistries(ctx)
	if err != nil {
		return err
	}
	if len(args.RegistryName) != 0 {
		foundRegistry := false
		for _, registry := range registries {
			if registry.Name == args.RegistryName {
				foundRegistry = true
			}
		}
		if !foundRegistry {
			return bcode.ErrAddonRegistryNotExist.SetMessage(fmt.Sprintf("specified registry %s not exist", args.RegistryName))
		}
	}
	for i, r := range registries {
		if len(args.RegistryName) != 0 && args.RegistryName != r.Name {
			continue
		}
		// TODO: response the additional info to velaux users
		_, err = pkgaddon.EnableAddon(ctx, name, args.Version, u.KubeClient, u.discoveryClient, u.Apply, u.KubeConfig, r, args.Args, u.addonRegistryCache, pkgaddon.FilterDependencyRegistries(i, registries), pkgaddon.AcknowledgeBreaking(args.Acknowledge...))
		if err == nil {
			return nil
		}

		// if reach this line error must is not nil
		if errors.Is(err, pkgaddon.ErrNotExist) {
			// one registry return addon not exist error, should not break other registry func
			continue
		}
		// except `addon not found`, other errors should return directly
		return enableError(err)
	}
	return bcode.ErrAddonNotExist
}

func (u *addonServiceImpl) DisableAddon(ctx context.Context, name string, force bool) error {
	if err := u.checkAddonUnmanaged(ctx, name); err != nil {
		return err
	}
	err := pkgaddon.DisableAddon(ctx, u.KubeClient, name, u.KubeConfig, force)
	if err != nil {
		klog.Errorf("delete application fail: %s", err.Error())
		return err
	}
	return nil
}

// ListEnabledAddon lists the addons whose Application is running. Other
// Applications an addon installs, such as its crates', carry its name too, so
// only the one named for the addon counts.
func (u *addonServiceImpl) ListEnabledAddon(ctx context.Context) ([]*apis.AddonBaseStatus, error) {
	apps := &v1beta1.ApplicationList{}
	if err := u.KubeClient.List(ctx, apps, client.InNamespace(types.DefaultKubeVelaNS), client.HasLabels{oam.LabelAddonName}); err != nil {
		return nil, err
	}
	var response []*apis.AddonBaseStatus
	for _, application := range apps.Items {
		if addonName := application.Labels[oam.LabelAddonName]; addonName != "" && application.Name == addonutil.Addon2AppName(addonName) {
			if application.Status.Phase != common2.ApplicationRunning {
				continue
			}
			response = append(response, &apis.AddonBaseStatus{
				Name:      addonName,
				Phase:     convertAppStateToAddonPhase(application.Status.Phase),
				Version:   application.Labels[oam.LabelAddonVersion],
				ManagedBy: addonManager(&application),
			})
		}
	}
	return response, nil
}

func (u *addonServiceImpl) UpdateAddon(ctx context.Context, name string, args apis.EnableAddonRequest) error {
	var app v1beta1.Application
	// check addon application whether exist
	err := u.KubeClient.Get(ctx, client.ObjectKey{
		Namespace: types.DefaultKubeVelaNS,
		Name:      addonutil.Addon2AppName(name),
	}, &app)
	if err != nil {
		return err
	}
	if manager := addonManager(&app); manager != nil {
		return errAddonManaged(name, manager)
	}

	registries, err := u.RegistryDS.ListRegistries(ctx)
	if err != nil {
		return err
	}

	for i, r := range registries {
		// TODO: response the additional info to velaux users
		_, err = pkgaddon.EnableAddon(ctx, name, args.Version, u.KubeClient, u.discoveryClient, u.Apply, u.KubeConfig, r, args.Args, u.addonRegistryCache, pkgaddon.FilterDependencyRegistries(i, registries), pkgaddon.AcknowledgeBreaking(args.Acknowledge...))
		if err == nil {
			return nil
		}
		if errors.Is(err, pkgaddon.ErrNotExist) {
			continue
		}
		// except `addon not found`, other errors should return directly
		return enableError(err)
	}
	return bcode.ErrAddonNotExist
}

func addonRegistryModelFromCreateAddonRegistryRequest(req apis.CreateAddonRegistryRequest) pkgaddon.Registry {
	return pkgaddon.Registry{
		Name:   req.Name,
		Git:    req.Git,
		OSS:    req.Oss,
		Gitee:  req.Gitee,
		Helm:   req.Helm,
		Gitlab: req.Gitlab,
	}
}

func mergeAddons(a1, a2 []*pkgaddon.UIData, registryName string) []*pkgaddon.UIData {
	for i, item := range a2 {
		if hasAddon(a1, item.Name) {
			continue
		}
		a2[i].RegistryName = registryName
		a1 = append(a1, a2[i])
	}
	return a1
}

// visibleAddons returns the addons not marked invisible.
func visibleAddons(addons []*pkgaddon.UIData) []*pkgaddon.UIData {
	var visible []*pkgaddon.UIData
	for _, a := range addons {
		if !a.Invisible {
			visible = append(visible, a)
		}
	}
	return visible
}

func hasAddon(addons []*pkgaddon.UIData, name string) bool {
	if name == "" {
		return true
	}
	for _, addon := range addons {
		if addon.Name == name {
			return true
		}
	}
	return false
}

func convertAppStateToAddonPhase(state common2.ApplicationPhase) apis.AddonPhase {
	switch state {
	case common2.ApplicationRunning:
		return apis.AddonPhaseEnabled
	default:
		return apis.AddonPhaseEnabling
	}
}

func renderAddonCustomUISchema(ctx context.Context, cli client.Client, addonName string, defaultSchema []*schema.UIParameter) []*schema.UIParameter {
	var cm v1.ConfigMap
	if err := cli.Get(ctx, k8stypes.NamespacedName{
		Namespace: types.DefaultKubeVelaNS,
		Name:      fmt.Sprintf("addon-uischema-%s", addonName),
	}, &cm); err != nil {
		if !errors2.IsNotFound(err) {
			klog.Errorf("find uischema configmap from cluster failure %s", err.Error())
		}
		return defaultSchema
	}
	data, ok := cm.Data[types.UISchema]
	if !ok {
		return defaultSchema
	}
	schema := []*schema.UIParameter{}
	if err := json.Unmarshal([]byte(data), &schema); err != nil {
		klog.Errorf("unmarshal ui schema failure %s", err.Error())
		return defaultSchema
	}
	return patchSchema(defaultSchema, schema)
}

// addonDefaultUISchema is the form generated from the addon's parameter, or
// one derived from its OpenAPI schema where none was generated.
func addonDefaultUISchema(addon *pkgaddon.UIData) []*schema.UIParameter {
	if addon.DefaultUISchema != nil {
		return addon.DefaultUISchema
	}
	return renderDefaultUISchema(addon.APISchema)
}

// addonManager is the Application whose addon component installed an addon's
// Application, which KubeVela labels with its parent's name and namespace.
func addonManager(app *v1beta1.Application) *apis.AddonManager {
	name, namespace := app.Labels[oam.LabelAppName], app.Labels[oam.LabelAppNamespace]
	if name == "" || (name == app.Name && namespace == app.Namespace) {
		return nil
	}
	return &apis.AddonManager{Name: name, Namespace: namespace}
}

// checkAddonUnmanaged refuses a change to an addon an Application manages: the
// Application would put its own version back, or leave its component pointing
// at an addon that is gone.
func (u *addonServiceImpl) checkAddonUnmanaged(ctx context.Context, name string) error {
	var app v1beta1.Application
	err := u.KubeClient.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: addonutil.Addon2AppName(name)}, &app)
	if errors2.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if manager := addonManager(&app); manager != nil {
		return errAddonManaged(name, manager)
	}
	return nil
}

func errAddonManaged(name string, manager *apis.AddonManager) error {
	return bcode.ErrAddonManagedByApplication.SetMessage(fmt.Sprintf(
		"addon %s is managed by application %s/%s; change it there", name, manager.Namespace, manager.Name))
}
