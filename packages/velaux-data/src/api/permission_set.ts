/** Allows or denies actions on resources; {projectName} is the project a set is granted in. */
export interface PermissionRule {
  resources: string[];
  actions: string[];
  /** Allow or Deny; absent is Allow. */
  effect?: string;
}

/** A named set of rules, defined once and granted in one project or in every project. */
export interface PermissionSet {
  name: string;
  alias?: string;
  description?: string;
  /** Shipped with VelaUX; it cannot be changed. */
  builtIn?: boolean;
  rules: PermissionRule[];
  /** How many grants name it. */
  grants: number;
  createTime?: string;
  updateTime?: string;
}

export interface PermissionSetRequest {
  name: string;
  alias?: string;
  description?: string;
  rules: PermissionRule[];
}

export interface ListPermissionSetsResponse {
  permissionSets: PermissionSet[];
}

/** Who a set is granted to: a user, an IdP group or a service account. */
export interface GrantSubject {
  kind: 'user' | 'group' | 'serviceAccount' | string;
  name: string;
}

export interface PermissionSetGrant {
  id: string;
  set: string;
  subject: GrantSubject;
  /** The project it applies in, or * for every project. */
  project: string;
  creator?: string;
  createTime?: string;
}

export interface ListGrantsResponse {
  grants: PermissionSetGrant[];
}

/** A resource and the actions routes check on it, with what each action also allows. */
export interface PermissionAction {
  resource: string;
  actions: string[];
  implies?: Record<string, string[]>;
}

export interface ListPermissionActionsResponse {
  resources: PermissionAction[];
}

/** A role or set applying to a subject, and how: platform or project, direct or group:<name>. */
export interface PermissionSource {
  kind: 'role' | 'permissionSet' | string;
  name: string;
  via: string;
  project?: string;
}

export interface EffectivePermissions {
  subject: GrantSubject;
  project?: string;
  from: PermissionSource[];
  rules?: PermissionRule[];
  /** The user a key acts as, when the subject is a key. */
  account?: string;
  /** The sets a key is held to: allowed where rules allow it and one of these, taken alone, does too. */
  keySets?: KeySetRules[];
  /** A key's own rules, held to as one more set. */
  keyRules?: PermissionRule[];
}

/** A set a key is held to, with its rules in every project; missing is one deleted since, which allows nothing. */
export interface KeySetRules {
  name: string;
  rules?: PermissionRule[];
  missing?: boolean;
}
