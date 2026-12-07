export interface SystemInfo {
  // mode is what the server is: a hub, or a portal over many hubs.
  mode?: 'hub' | 'portal';
  systemVersion?: {
    // velaVersion is the KubeVela library VelaUX was built with.
    velaVersion: string;
    gitVersion: string;
    // kubeVelaVersion is the KubeVela controller's, as installed on the cluster.
    kubeVelaVersion?: string;
  };
  installTime: string;
  // experimentalFeatures are the experimental features an admin has switched on.
  experimentalFeatures?: string[];
  // experimentalAvailable are the experimental features an admin may switch on here: those whose
  // feature gate VelaUX was started with.
  experimentalAvailable?: string[];
  enableCollection: boolean;
  // capabilities are what the cluster's KubeVela controller can do.
  capabilities?: ControllerCapabilities;
  loginType?: string;
  // ssoOnly is password sign-in switched off under SSO by dex.
  ssoOnly?: boolean;
  // loginSetByInstall is the sign-in set by the install, not changeable here.
  loginSetByInstall?: boolean;
  platformID: string;
  statisticInfo: {
    clusterCount?: string;
    appCount?: string;
    enableAddonList?: Record<string, string>;
    componentDefinitionTopList?: string[];
    traitDefinitionTopList?: string[];
    workflowDefinitionTopList?: string[];
    policyDefinitionTopList?: string[];
    updateTime: string;
  };
  dexUserDefaultProjects?: Array<{
    name: string;
    roles: string[];
  }>;
}

export interface UpdateSystemInfo {
  enableCollection: boolean;
  loginType: 'local' | 'dex';
  velaAddress: string;
  dexUserDefaultProjects?: Array<{
    name: string;
    roles: string[];
  }>;
}

export interface DexConfig {
  clientID: string;
  clientSecret: string;
  issuer: string;
  redirectURL: string;
}

// ControllerCapabilities are the features of the cluster's KubeVela controller
// that VelaUX offers only where it has them.
export interface ControllerCapabilities {
  velaCoreVersion?: string;
  reconcileInterval: boolean;
  workflowRestart: boolean;
  // workflowLoops is whether it runs a workflow step's forEach.
  workflowLoops: boolean;
  // globalSharedWorkflows is whether an Application in any namespace can run
  // a shared Workflow in the system namespace.
  globalSharedWorkflows: boolean;
}
