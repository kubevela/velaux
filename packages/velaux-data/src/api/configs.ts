import type { UIParam, WorkflowStepStatus } from './application';

export interface ConfigTemplate {
  name: string;
  namespace: string;
  alias?: string;
  description?: string;
  scope: string;
  sensitive: boolean;
  createTime: string;
  // legacy marks a template kept as a config-template ConfigMap, not a ConfigTemplate.
  legacy?: boolean;
}

export interface ConfigTemplateDetail extends ConfigTemplate {
  schema: any;
  uiSchema: UIParam[];
}

// AddonRef names the addon version a form enables.
export interface AddonRef {
  name: string;
  registry?: string;
  version?: string;
}

// AddonConfigTemplate is a system Config template an addon version ships, as
// its registry serves it. installed says the cluster already has one of that
// name, which the Configs API then serves.
export interface AddonConfigTemplate extends ConfigTemplate {
  installed: boolean;
  uiSchema: UIParam[];
}

export interface CreateAddonCredentialRequest {
  template: string;
  name: string;
  alias?: string;
  description?: string;
  properties: Record<string, any>;
}

// AddonCredential is the Secret an addon credential was written to, as
// vela-system/<name>, and the keys it holds.
export interface AddonCredential {
  secret: string;
  keys: string[];
}

export interface ListTemplateResponse {
  templates?: ConfigTemplate[];
}

export interface NamespacedName {
  name: string;
  namespace?: string;
}

export interface CreateConfigRequest extends UpdateConfigRequest {
  name: string;
  template: NamespacedName;
}

export interface UpdateConfigRequest {
  alias?: string;
  description?: string;
  properties?: string;
  // propertiesFrom reads the properties from a Secret key instead of properties.
  propertiesFrom?: PropertiesFrom;
}

// PropertiesFrom names the key of a Secret, in the config's namespace, holding
// its properties as a JSON object; the key defaults to properties.
export interface PropertiesFrom {
  secretRef: { name: string; key?: string };
}

// SecretSummary is a Secret a config may read its properties from: never its values.
export interface SecretSummary {
  name: string;
  type: string;
  keys: string[];
}

export interface Config {
  name: string;
  alias?: string;
  description?: string;
  createdTime: string;
  template: NamespacedName;
  templateAlias?: string;
  sensitive: boolean;
  // project is the project the config was read in; empty for a global read.
  project?: string;
  properties?: Record<string, any>;
  propertiesFrom?: PropertiesFrom;
  shared: boolean;
  targets?: TargetClusterStatus[];
  // legacy marks a config kept as a Secret VelaUX writes, not a Config.
  legacy?: boolean;
  // phase and message are a Config's status.
  phase?: string;
  message?: string;
}

export interface ConfigDistribution {
  name: string;
  createTime: string;
  configs: Array<{ name: string; namespace: string }>;
  targets: TargetCluster[];
  application: { name: string; namespace: string };
  status?: {
    status: string;
    workflow?: {
      steps?: WorkflowStepStatus[];
    };
  };
}

export interface TargetCluster {
  clusterName?: string;
  namespace: string;
}

export interface TargetClusterStatus extends TargetCluster {
  status: string;
  message: string;
}

export interface CreateConfigDistribution {
  name: string;
  targets: TargetCluster[];
  configs: NamespacedName[];
}
