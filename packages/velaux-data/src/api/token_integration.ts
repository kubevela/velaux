import type { PermissionRule } from './permission_set';

/** One claim a token must carry for a rule to match. */
export interface ClaimMatch {
  claim: string;
  /** equals, prefix, or glob where globs are switched on. */
  op: string;
  value: string;
}

/** Which tokens act as a service account, and what they may do. */
export interface TokenRule {
  id?: string;
  claims: ClaimMatch[];
  account: string;
  permissions: string[];
  /** Rules of its own, held to as one more set. */
  rules?: PermissionRule[];
  hubLabels?: string[];
}

/** A provider whose tokens machines sign in with. */
export interface TokenIntegration {
  name: string;
  alias?: string;
  /** okta, github, kubernetes or oidc. */
  type: string;
  issuer: string;
  audience: string;
  /** Where the signing keys are, when OIDC discovery at the issuer cannot find them. */
  jwksURL?: string;
  /** PEM CA to trust when fetching keys. */
  caBundle?: string;
  disabled?: boolean;
  /** Declared by the install, in its tokenIntegrations, and changed only there. */
  installed?: boolean;
  /** Checked in order; the first whose claims all match wins. */
  rules?: TokenRule[];
  createTime?: string;
  lastUsedAt?: string;
  /** The subject of the last token signed in with. */
  lastUsedBy?: string;
}

export interface ListTokenIntegrationsResponse {
  integrations: TokenIntegration[];
}

/** What a token would sign in as, or why not. */
export interface TokenTestResult {
  integration?: string;
  verified: boolean;
  problem?: string;
  /** The matching rule, counted from 1; absent is none. */
  rule?: number;
  account?: string;
  permissions?: string[];
  /** Rules of its own, held to as one more set. */
  rules?: PermissionRule[];
  hubLabels?: string[];
  claims?: Record<string, unknown>;
}

/** How machines may sign in to this VelaUX. */
export interface MachineAccess {
  /** Personal access keys are refused, made or used. */
  personalKeysOff: boolean;
  /** Service access keys are refused, made or used. */
  serviceKeysOff: boolean;
  /** Token rules may match a claim by glob pattern. */
  globs: boolean;
  /** Users whose personal and service keys may only read. */
  readOnlyUsers?: string[];
  /** Groups whose members' personal and service keys may only read. */
  readOnlyGroups?: string[];
}
