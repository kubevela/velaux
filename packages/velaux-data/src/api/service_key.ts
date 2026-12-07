import type { PermissionRule } from './permission_set';

export interface ServiceKey {
  id: string;
  name: string;
  scope: string;
  creator: string;
  createTime?: string;
  expiresAt?: string;
  lastUsedAt?: string;
  lastUsedFrom?: string;
  /** The networks (CIDRs) the key may be used from; absent is any. */
  allowedFrom?: string[];
  /** The service account a service key acts as. */
  account?: string;
  /** The permission sets a personal or service key is held to, such as applications-read or hubs-join. */
  permissions?: string[];
  /** Rules of its own, held to as one more set. */
  rules?: PermissionRule[];
  /** The key=value labels a personal or service key on a Global Portal is limited to; absent is every hub. */
  hubLabels?: string[];
}

export interface ListServiceKeysResponse {
  keys: ServiceKey[];
  /** The longest a key made here may live. */
  maxLifetimeHours?: number;
}

export interface CreateServiceKeyRequest {
  name: string;
  scope: string;
  expiresAt?: string;
  /** The networks (CIDRs, or single addresses) the key may be used from. */
  allowedFrom?: string[];
  /** The service account a service key acts as; only a service key names one. */
  account?: string;
  permissions?: string[];
  /** Rules of its own, held to as one more set. */
  rules?: PermissionRule[];
  hubLabels?: string[];
}

/** The key itself is in this response and nowhere else. */
export interface CreateServiceKeyResponse extends ServiceKey {
  key: string;
}

/** How a hub tells who a portal is calling for. */
export interface PortalTrust {
  /** The login provider whose ID tokens the hub accepts. */
  issuer?: string;
  /** The client ID those tokens are issued to: the portal's. */
  audience?: string;
  /** The portal's Ed25519 public key, base64, for its local users. */
  portalKey?: string;
  /** Let a portal name a user without proving who they are. */
  allowNames?: boolean;
  /** Which platform roles the hub takes on the portal's own word: none (empty), 'view' or 'all'. */
  portalRoles?: '' | 'view' | 'all';
  /** Which project roles the hub takes from the portal's groups: none (empty), 'view' or 'all'. */
  portalProjectRoles?: '' | 'view' | 'all';
  /** The CI providers whose job tokens the hub checks itself, for jobs the portal signs in. */
  jobIssuers?: JobIssuer[];
  /** The service accounts the portal may say such a job acts as. */
  jobAccounts?: string[];
  /** The portal's sign-in connectors whose users the hub takes, "local" for the portal's own password users; empty takes any. */
  allowedConnectors?: string[];
  /** allowedConnectors set by the install, not changeable here. */
  connectorsSetByInstall?: boolean;
  /** The login provider groups, one of which a person the portal signs in must be in; empty takes anyone. */
  requiredGroups?: string[];
  /** requiredGroups set by the install, not changeable here. */
  groupsSetByInstall?: boolean;
}

/** A CI provider whose job tokens a hub accepts through its portal. */
export interface JobIssuer {
  issuer: string;
  audience: string;
}
