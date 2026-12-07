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

package config

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kubevela/pkg/util/profiling"
	"github.com/spf13/pflag"

	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// Config config for server
type Config struct {
	// api server bind address
	BindAddr string
	// TLSSecret is the Secret in vela-system VelaUX also serves https from,
	// on TLSBindAddr; empty serves plain http only.
	TLSSecret string
	// TLSBindAddr is where https is served beside BindAddr's http.
	TLSBindAddr string
	// TLSHosts are the names VelaUX is reached by, which a certificate it
	// makes is issued for.
	TLSHosts []string
	// LocalHub is the name a hub on a portal's own cluster joins as, and
	// LocalHubTokenSecret the Secret in vela-system the portal keeps its join
	// token in until it has joined.
	LocalHub            string
	LocalHubTokenSecret string
	// LocalHubURL is the address the local hub joins with, the only one its
	// token is good for.
	LocalHubURL string
	// TrustedProxies are the networks of the proxies in front of VelaUX, whose
	// X-Forwarded-For names the caller.
	TrustedProxies []string
	// ServiceKeyLifetime is the longest a service key made here lives.
	ServiceKeyLifetime time.Duration
	// HubKeyRenewAt is how far through its life, in percent, a portal has a
	// hub replace the key it calls that hub with.
	HubKeyRenewAt int

	// PortalAllowedConnectors are the portal sign-in connectors whose users a
	// hub takes, applied at every start. Empty leaves it to the hub's settings.
	PortalAllowedConnectors []string
	// PortalRequiredGroups are the groups, one of which a person the portal
	// signs in must be in for a hub to take them, applied at every start.
	// Empty leaves it to the hub's settings.
	PortalRequiredGroups []string
	// RBACConfigMap is the ConfigMap in vela-system holding the group mappings
	// and the platform roles groups grant.
	RBACConfigMap string
	// PlatformRolesConfigMap is the ConfigMap in vela-system the install keeps
	// the platform roles groups grant in; empty reads them from RBACConfigMap.
	PlatformRolesConfigMap string
	// CustomisationConfigMap is the ConfigMap in vela-system holding how this
	// VelaUX is branded.
	CustomisationConfigMap string
	// monitor metric path
	MetricPath string

	// Datastore config
	Datastore datastore.Config

	// LeaderConfig for leader election
	LeaderConfig leaderConfig

	// AddonCacheTime is how long between two cache operations
	AddonCacheTime time.Duration

	// DisableStatisticCronJob close the calculate system info cronJob
	DisableStatisticCronJob bool

	// KubeBurst the burst of kube client
	KubeBurst int

	// KubeQPS the QPS of kube client
	KubeQPS float64

	// RateLimits bounds how often callers may call and try to sign in.
	RateLimits RateLimits

	// AllHubsCacheMB bounds, in MiB, the hubs' answers a portal keeps for its All Hubs pages.
	AllHubsCacheMB int

	// WorkflowVersion is the version of workflow
	WorkflowVersion string

	PluginConfig PluginConfig

	DexServerURL string
	// TokenIntegrationsConfigMap is the ConfigMap in vela-system listing the
	// token integrations the install declares; empty declares none.
	TokenIntegrationsConfigMap string
	// DexConfigSecret is the Secret in vela-system holding Dex's config.
	DexConfigSecret string

	// ExitOnLostLeader will exit the process if this server lost the leader election, set this to true for debugging
	ExitOnLostLeader bool

	// EnableCelExpressions offers $( ) expression editing in forms even when
	// the controller publishes its EnableCelExpressions gate as off, or
	// publishes no gates.
	EnableCelExpressions bool

	// Mode is what this VelaUX serves: ModeHub or ModePortal.
	Mode string

	// Join is a hub adding itself to a portal at start, with a join token.
	Join JoinConfig

	// InitAdminSecret is the namespace/name of a Secret, with the keys
	// username, password and email, the first admin is made from.
	InitAdminSecret string

	// SSO is sign-in through Dex, set by the install and applied at every
	// start. Unset leaves the login mode to Platform settings.
	SSO OptionalBool

	// DisablePasswordLogin stops password sign-in in Dex too; it needs SSO.
	DisablePasswordLogin OptionalBool

	// PublicURL is the address users reach VelaUX at, which Dex's issuer and
	// callback are built from.
	PublicURL string
}

// JoinConfig is how a hub adds itself to a portal. The token is read from
// the VELAUX_PORTAL_JOIN_TOKEN environment variable, kept out of the command line.
type JoinConfig struct {
	PortalURL string
	Token     string
	Name      string
	Alias     string
	URL       string
	Labels    map[string]string
	CABundle  string
	// PortalCABundle is the CA the portal's certificate is checked against.
	PortalCABundle string
	// TokenFile and PortalCAFile are reread at each attempt, for Secrets
	// mounted before the portal writes them.
	TokenFile    string
	PortalCAFile string
	// TokenSecret and PortalCASecret name Secrets in vela-system read at each
	// attempt, missing until the portal on this cluster is installed.
	TokenSecret    string
	PortalCASecret string
	AllowedFrom    []string
}

// JoinTokenEnv holds the join token a hub joins its portal with.
const JoinTokenEnv = "VELAUX_PORTAL_JOIN_TOKEN"

// PortalCABundleEnv holds the portal's CA when --portal-ca-bundle is unset,
// so it can come from a Secret.
const PortalCABundleEnv = "VELAUX_PORTAL_CA_BUNDLE"

// OptionalBool is a boolean flag that knows whether it was given.
type OptionalBool struct {
	Given bool
	Value bool
}

func (b *OptionalBool) String() string { return strconv.FormatBool(b.Value) }

// Set parses the flag's value.
func (b *OptionalBool) Set(s string) error {
	v, err := strconv.ParseBool(s)
	if err != nil {
		return err
	}
	b.Given, b.Value = true, v
	return nil
}

// Type names the flag's type in help.
func (b *OptionalBool) Type() string { return "bool" }

// The login modes the sign-in flags set.
const (
	LoginLocal   = "local"
	LoginDex     = "dex"
	LoginSSOOnly = "sso-only"
)

// PluginConfig the plugin directory config
type PluginConfig struct {
	CorePluginPath   string
	CustomPluginPath []string
}

type leaderConfig struct {
	ID       string
	LockName string
	Duration time.Duration
}

// NewConfig  returns a Config struct with default values
const (
	// ModeHub serves one KubeVela control plane: the default.
	ModeHub = "hub"
	// ModePortal serves many hubs: its own sign-in and users, and each hub's
	// pages under /hubs/<hub>, forwarded with that hub's service key.
	ModePortal = "portal"
)

func NewConfig() *Config {
	return &Config{
		BindAddr:               "0.0.0.0:8000",
		TLSBindAddr:            "0.0.0.0:8443",
		MetricPath:             "/metrics",
		ServiceKeyLifetime:     90 * 24 * time.Hour,
		HubKeyRenewAt:          67,
		Mode:                   ModeHub,
		RBACConfigMap:          "velaux-rbac-cm",
		CustomisationConfigMap: "velaux-configuration",
		Datastore: datastore.Config{
			Type:     "kubeapi",
			Database: "kubevela",
			URL:      "",
		},
		LeaderConfig: leaderConfig{
			ID:       uuid.New().String(),
			LockName: "apiserver-lock",
			Duration: time.Second * 5,
		},
		AddonCacheTime:          time.Minute * 10,
		DisableStatisticCronJob: false,
		KubeQPS:                 100,
		KubeBurst:               300,
		AllHubsCacheMB:          512,
		RateLimits: RateLimits{
			CallsPerSecond:         20,
			CallBurst:              60,
			SignInsPerMinute:       5,
			SignInBurst:            10,
			SourceSignInsPerMinute: 30,
			SourceSignInBurst:      30,
		},
		PluginConfig: PluginConfig{
			CorePluginPath:   "core-plugins",
			CustomPluginPath: []string{"plugins"},
		},
		DexServerURL:     "http://dex.vela-system:5556",
		DexConfigSecret:  "dex-config",
		LocalHubURL:      "https://velaux-server.vela-system.svc:8443",
		ExitOnLostLeader: true,
	}
}

// LoginMode is the login the sign-in flags set: local, dex or sso-only, or
// empty when neither flag was given.
func (s *Config) LoginMode() string {
	switch {
	case !s.SSO.Given && !s.DisablePasswordLogin.Given:
		return ""
	case !s.SSO.Value:
		return LoginLocal
	case s.DisablePasswordLogin.Value:
		return LoginSSOOnly
	default:
		return LoginDex
	}
}

// Validate validate generic server run options
func (s *Config) Validate() []error {
	var errs []error

	if s.Datastore.Type != "mongodb" && s.Datastore.Type != "kubeapi" && s.Datastore.Type != "postgres" {
		errs = append(errs, fmt.Errorf("not support datastore type %s", s.Datastore.Type))
	}
	if s.Mode != ModeHub && s.Mode != ModePortal {
		errs = append(errs, fmt.Errorf("unknown mode %q: use %s or %s", s.Mode, ModeHub, ModePortal))
	}
	if (s.LocalHub == "") != (s.LocalHubTokenSecret == "") || (s.LocalHub != "" && s.Mode != ModePortal) {
		errs = append(errs, fmt.Errorf("--local-hub and --local-hub-token-secret go together, on a portal"))
	}
	if s.Join.PortalURL != "" && (s.Mode == ModePortal || s.Join.Name == "" || s.Join.URL == "") {
		errs = append(errs, fmt.Errorf("--portal-url needs --hub-name and --hub-url, and a hub to join it"))
	}
	if s.ServiceKeyLifetime < 2*time.Hour {
		errs = append(errs, fmt.Errorf("--service-key-lifetime %s is too short: a rotated key overlaps its successor by an hour", s.ServiceKeyLifetime))
	}
	if s.HubKeyRenewAt < 1 || s.HubKeyRenewAt > 99 {
		errs = append(errs, fmt.Errorf("--hub-key-renew-at %d is not a percentage from 1 to 99", s.HubKeyRenewAt))
	}
	for _, p := range s.TrustedProxies {
		if _, _, err := net.ParseCIDR(strings.TrimSpace(p)); err != nil {
			errs = append(errs, fmt.Errorf("trusted proxy %q is not a CIDR", p))
		}
	}
	switch {
	case s.DisablePasswordLogin.Value && !s.SSO.Value:
		errs = append(errs, fmt.Errorf("--disable-password-login needs --sso: local sign-in is passwords"))
	case s.SSO.Value && s.PublicURL == "":
		errs = append(errs, fmt.Errorf("--sso needs --public-url, the address Dex sends users back to"))
	}

	return errs
}

// AddFlags adds flags to the specified FlagSet
func (s *Config) AddFlags(fs *pflag.FlagSet, c *Config) {
	fs.StringVar(&s.BindAddr, "bind-addr", c.BindAddr, "The bind address used to serve the http APIs.")
	fs.StringVar(&s.TLSSecret, "tls-secret", c.TLSSecret, "A Secret in vela-system to also serve https from, on --tls-bind-addr: its tls.crt and tls.key, or, when it does not exist, a CA and a certificate for --tls-hosts that VelaUX makes and renews there. Unset serves plain http only.")
	fs.StringVar(&s.TLSBindAddr, "tls-bind-addr", c.TLSBindAddr, "The bind address https is served on, with --tls-secret, beside --bind-addr's http.")
	fs.StringVar(&s.LocalHub, "local-hub", c.LocalHub, "In portal mode, the name a hub on this cluster joins as; the portal keeps a join token for it in --local-hub-token-secret until it has joined.")
	fs.StringVar(&s.LocalHubURL, "local-hub-url", c.LocalHubURL, "In portal mode, the address the local hub joins with; its join token is good for no other.")
	fs.StringVar(&s.LocalHubTokenSecret, "local-hub-token-secret", c.LocalHubTokenSecret, "In portal mode, the Secret in vela-system the local hub's join token is kept in, under the key token.")
	fs.StringSliceVar(&s.TLSHosts, "tls-hosts", c.TLSHosts, "The names VelaUX is reached by, such as velaux-server.vela-system.svc, for the certificate --tls-secret makes.")
	fs.StringSliceVar(&s.TrustedProxies, "trusted-proxies", c.TrustedProxies, "Networks (CIDRs) of the proxies in front of VelaUX, whose X-Forwarded-For names the caller a service key's networks are checked against.")
	fs.DurationVar(&s.ServiceKeyLifetime, "service-key-lifetime", c.ServiceKeyLifetime, "The longest a service key made on this VelaUX lives, and how long one lives unless asked for less.")
	fs.IntVar(&s.HubKeyRenewAt, "hub-key-renew-at", c.HubKeyRenewAt, "In portal mode, how far through its life, in percent, each hub's key is replaced.")
	fs.StringSliceVar(&s.PortalAllowedConnectors, "portal-allowed-connectors", c.PortalAllowedConnectors, "On a hub, the portal's sign-in connectors (such as okta-eu, or local for the portal's own password users) whose users this hub takes through the portal, applied at every start. Unset leaves it to the hub's settings.")
	fs.StringSliceVar(&s.PortalRequiredGroups, "portal-required-groups", c.PortalRequiredGroups, "On a hub, the login provider groups, one of which a person signed in through the portal must be in for this hub to take them, applied at every start. Unset leaves it to the hub's settings.")
	fs.StringVar(&s.RBACConfigMap, "rbac-configmap", c.RBACConfigMap, "The ConfigMap in vela-system holding the group mappings, and the platform roles groups grant unless --platform-roles-configmap is set. Give each VelaUX on a cluster its own.")
	fs.StringVar(&s.PlatformRolesConfigMap, "platform-roles-configmap", c.PlatformRolesConfigMap, "The ConfigMap in vela-system the install keeps the platform roles groups grant in, under the key platformRoles.")
	fs.StringVar(&s.CustomisationConfigMap, "customisation-configmap", c.CustomisationConfigMap, "The ConfigMap in vela-system holding how this VelaUX is branded. Give each VelaUX on a cluster its own.")
	fs.StringVar(&s.MetricPath, "metrics-path", c.MetricPath, "The path to expose the metrics.")
	fs.StringVar(&s.InitAdminSecret, "init-admin-secret", c.InitAdminSecret, "A Secret, as namespace/name with the keys username, password and email, to make the first admin from at start-up. Set, the first visitor cannot set up the admin.")
	fs.Var(&s.SSO, "sso", "Sign in through Dex, applied at every start and then not changeable in Platform settings; --sso=false sets local sign-in the same way. Unset leaves it to Platform settings.")
	fs.Lookup("sso").NoOptDefVal = "true"
	fs.Var(&s.DisablePasswordLogin, "disable-password-login", "With --sso, no password sign-in anywhere: Dex holds no passwords and the setup page is never offered.")
	fs.Lookup("disable-password-login").NoOptDefVal = "true"
	fs.StringVar(&s.PublicURL, "public-url", c.PublicURL, "The address users reach VelaUX at, such as https://velaux.example.com; needed with --sso.")
	fs.StringVar(&s.Datastore.Type, "datastore-type", c.Datastore.Type, "Metadata storage driver type, support kubeapi and mongodb")
	fs.StringVar(&s.Datastore.Database, "datastore-database", c.Datastore.Database, "Metadata storage database name, takes effect when the storage driver is mongodb.")
	fs.StringVar(&s.Datastore.URL, "datastore-url", c.Datastore.URL, "Metadata storage database url,takes effect when the storage driver is mongodb.")
	fs.StringVar(&s.LeaderConfig.ID, "id", c.LeaderConfig.ID, "the holder identity name")
	fs.StringVar(&s.LeaderConfig.LockName, "lock-name", c.LeaderConfig.LockName, "the lease lock resource name")
	fs.DurationVar(&s.LeaderConfig.Duration, "duration", c.LeaderConfig.Duration, "the lease lock resource name")
	fs.DurationVar(&s.AddonCacheTime, "addon-cache-duration", c.AddonCacheTime, "how long between two addon cache operation")
	fs.BoolVar(&s.DisableStatisticCronJob, "disable-statistic-cronJob", c.DisableStatisticCronJob, "close the system statistic info calculating cronJob")
	fs.Float64Var(&s.KubeQPS, "kube-api-qps", c.KubeQPS, "the qps for kube clients. Low qps may lead to low throughput. High qps may give stress to api-server.")
	fs.IntVar(&s.KubeBurst, "kube-api-burst", c.KubeBurst, "the burst for kube clients. Recommend setting it qps*3.")
	fs.IntVar(&s.AllHubsCacheMB, "all-hubs-cache-size", c.AllHubsCacheMB, "the MiB of hubs' answers a portal keeps for its All Hubs pages; past it the least recently used go.")
	fs.Float64Var(&s.RateLimits.CallsPerSecond, "rate-limit-calls", c.RateLimits.CallsPerSecond, "the calls a second each signed-in caller may make, counted by each replica on its own; 0 is no limit.")
	fs.IntVar(&s.RateLimits.CallBurst, "rate-limit-call-burst", c.RateLimits.CallBurst, "the calls each signed-in caller may make at once.")
	fs.Float64Var(&s.RateLimits.SignInsPerMinute, "rate-limit-sign-ins", c.RateLimits.SignInsPerMinute, "the sign-in tries a minute for one name from one address, counted by each replica on its own; 0 is no limit.")
	fs.IntVar(&s.RateLimits.SignInBurst, "rate-limit-sign-in-burst", c.RateLimits.SignInBurst, "the sign-in tries for one name from one address at once.")
	fs.Float64Var(&s.RateLimits.SourceSignInsPerMinute, "rate-limit-source-sign-ins", c.RateLimits.SourceSignInsPerMinute, "the sign-in tries a minute from one address, for any name, counted by each replica on its own; 0 is no limit.")
	fs.IntVar(&s.RateLimits.SourceSignInBurst, "rate-limit-source-sign-in-burst", c.RateLimits.SourceSignInBurst, "the sign-in tries from one address at once, for any name.")
	fs.StringVar(&s.WorkflowVersion, "workflow-version", c.WorkflowVersion, "the version of workflow to meet controller requirement.")
	fs.StringVar(&s.DexServerURL, "dex-server", c.DexServerURL, "The address of Dex's Service, which VelaUX proxies /dex to.")
	fs.StringVar(&s.TokenIntegrationsConfigMap, "token-integrations-configmap", c.TokenIntegrationsConfigMap, "The ConfigMap in vela-system whose integrations key lists the token integrations the install declares, applied at start and every 5 minutes; they can be changed only there.")
	fs.StringVar(&s.DexConfigSecret, "dex-config-secret", c.DexConfigSecret, "The Secret in vela-system VelaUX writes Dex's config to, and Dex reads it from.")
	fs.StringArrayVar(&s.PluginConfig.CustomPluginPath, "plugin-path", c.PluginConfig.CustomPluginPath, "the path of the plugin directory")
	fs.BoolVar(&s.ExitOnLostLeader, "exit-on-lost-leader", c.ExitOnLostLeader, "exit the process if this server lost the leader election")
	fs.StringVar(&s.Mode, "mode", c.Mode, "what this VelaUX serves: hub (one KubeVela control plane) or portal (many hubs)")
	fs.StringVar(&s.Join.PortalURL, "portal-url", c.Join.PortalURL, "A portal for this hub to join at start, with the join token in $"+JoinTokenEnv+"; once joined, it is not joined again.")
	fs.StringVar(&s.Join.Name, "hub-name", c.Join.Name, "This hub's name in the portal it joins.")
	fs.StringVar(&s.Join.Alias, "hub-alias", c.Join.Alias, "This hub's display name in the portal it joins.")
	fs.StringVar(&s.Join.URL, "hub-url", c.Join.URL, "Where the portal reaches this hub's VelaUX: https, with no path.")
	fs.StringToStringVar(&s.Join.Labels, "hub-labels", c.Join.Labels, "This hub's labels in the portal it joins, as key=value pairs.")
	fs.StringVar(&s.Join.CABundle, "hub-ca-bundle", c.Join.CABundle, "The CA bundle the portal checks this hub's certificate against, if it is not one the portal trusts.")
	fs.StringVar(&s.Join.PortalCABundle, "portal-ca-bundle", c.Join.PortalCABundle, "The CA bundle this hub checks the portal's certificate against when joining it, if it is not one the system trusts; unset reads $"+PortalCABundleEnv+".")
	fs.StringVar(&s.Join.TokenFile, "portal-join-token-file", c.Join.TokenFile, "A file holding the join token, reread at each attempt, such as a Secret the portal writes; it is used over $"+JoinTokenEnv+", and a refused join is tried again with whatever it holds next.")
	fs.StringVar(&s.Join.TokenSecret, "portal-join-token-secret", c.Join.TokenSecret, "A Secret in vela-system whose token key holds the join token, read at each attempt, such as the one the portal on this cluster writes; it is used over the file and $"+JoinTokenEnv+".")
	fs.StringVar(&s.Join.PortalCASecret, "portal-ca-secret", c.Join.PortalCASecret, "A Secret in vela-system whose ca.crt the portal's certificate is checked against, read at each attempt, such as the portal's serving Secret on this cluster.")
	fs.StringVar(&s.Join.PortalCAFile, "portal-ca-bundle-file", c.Join.PortalCAFile, "A file holding the CA bundle the portal's certificate is checked against, reread at each attempt, such as the ca.crt of the portal's serving Secret.")
	fs.StringSliceVar(&s.Join.AllowedFrom, "hub-key-allowed-from", c.Join.AllowedFrom, "The networks (CIDRs) the key made for the portal may be used from.")
	fs.BoolVar(&s.EnableCelExpressions, "enable-cel-expressions", c.EnableCelExpressions, "offer $( ) expression editing in forms whatever the controller's EnableCelExpressions feature gate; without it, the gate the controller publishes decides")
	profiling.AddFlags(fs)
}

// RateLimits bounds how often each caller may call and try to sign in, per
// replica. A rate of 0 is no limit.
type RateLimits struct {
	// CallsPerSecond and CallBurst bound each signed-in caller: the user a
	// request acts as, with the key it came with.
	CallsPerSecond float64
	CallBurst      int
	// SignInsPerMinute and SignInBurst bound tries of one name from one address.
	SignInsPerMinute float64
	SignInBurst      int
	// SourceSignInsPerMinute and SourceSignInBurst bound tries from one address, for any name.
	SourceSignInsPerMinute float64
	SourceSignInBurst      int
}
