export interface DefinitionType {
  type: string;
}

export interface DefinitionMenuType {
  name: string;
  type: string;
}

export interface DefinitionBase {
  // namespace is where the definition is; scope says whether that is its
  // project's or the system namespace.
  namespace?: string;
  scope?: 'project' | 'global';
  // overridden: a global definition the project has one of its name for.
  overridden?: boolean;
  // name is the definition object's; type is how an Application names it, its
  // name or crate/line/name for a crate's.
  name: string;
  type?: string;
  alias?: string;
  description?: string;
  icon?: string;
  status: string;
  labels: Record<string, string>;
  ownerAddon: string;
  workloadType: string;
  category?: string;
  // requiresAddon names the addon the definition only works with: pickers
  // offer it disabled until that addon is enabled.
  requiresAddon?: string;

  component?: any;
  trait?: {
    definitionRef?: { name: string; version: string };
    podDisruptive: boolean;
    appliesToWorkloads: string[];
  };
  policy?: any;
  workflowStep?: any;
  // policyScope is how KubeVela applies a policy: Builtin, consumed by KubeVela
  // itself; Workload, rendered with the components; or Application.
  policyScope?: 'Builtin' | 'Workload' | 'Application';
  restrictions?: DefinitionRestrictions;
  // unusableIn are the namespaces asked about whose Applications the
  // restrictions keep from using the definition.
  unusableIn?: string[];
  // abstract marks a definition that may only be extended, never used by an
  // Application directly.
  abstract?: boolean;
  // extends names the definition this one is built on.
  extends?: string;
  // replaces are the types the definition declares it replaces: an Application naming one, where no definition has
  // that name, renders this one instead.
  replaces?: string[];
  // deprecated marks a definition labelled deprecated or left out by an addon
  // upgrade. Unless deprecatedPermitted, it is listed only on the Definitions pages.
  deprecated?: boolean;
  // deprecatedPermitted admits a new use of a deprecated definition, with a warning.
  deprecatedPermitted?: boolean;
  // deprecatedBy is what left it out, such as "addon fluxcd@4.0.0".
  deprecatedBy?: string;
  // retired marks a definition no new use may name.
  retired?: boolean;
  // currentLine marks the highest ranking stable line of a crate's definition
  // installed in more than one line.
  currentLine?: boolean;
}

export interface LabelSelectorRequirement {
  key: string;
  operator: 'In' | 'NotIn' | 'Exists' | 'DoesNotExist';
  values?: string[];
}

export interface LabelSelector {
  matchLabels?: Record<string, string>;
  matchExpressions?: LabelSelectorRequirement[];
}

// NamespaceQuota caps how many times the namespaces it matches may use a
// definition: warn flags the level, limit refuses beyond it. An entry naming no
// namespaces is the default for every namespace no earlier entry matched.
export interface NamespaceQuota {
  namespaces?: string[];
  namespaceSelector?: LabelSelector;
  warn?: number;
  limit?: number;
}

// DefinitionRestrictions are the namespaces whose Applications may use a
// definition, by name or glob, or by the Namespace's labels, and its quota.
export interface DefinitionRestrictions {
  namespaces?: string[];
  namespaceSelector?: LabelSelector;
  quota?: NamespaceQuota[];
}

// NamespaceUsage is one namespace's use of a definition, counted as the
// Application webhook counts it, against the quota entry governing it.
export interface NamespaceUsage {
  namespace: string;
  used: number;
  warn?: number;
  limit?: number;
  state: 'ok' | 'warn' | 'over' | 'exempt' | 'unlimited';
}

export interface DefinitionUsageResponse {
  usage?: NamespaceUsage[];
}
