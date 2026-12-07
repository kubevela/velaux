import type { NameAlias } from './env';

export type User = {
  name: string;
  alias?: string;
  email?: string;
  createTime?: string;
  lastLoginTime?: string;
  enable?: boolean;
  password?: string;
  disabled?: boolean;
  roles?: NameAlias[];
  /** A service account: no password or email, acting only through service access keys. */
  service?: boolean;
  /** A service account this hub made for its Global Portal's account of the same name. */
  fromPortal?: boolean;
  /** A service account the install declares for its token integrations. */
  installed?: boolean;
  /** The user's own limit on calls; absent is the server's. */
  callLimit?: CallLimit;
  /** Puts the user back on the server's limit, when updating. */
  defaultCallLimit?: boolean;
  // signIn is how the user last signed in: password, or sso: and the Dex connector.
  signIn?: string;
  /** A user an identity provider manages over SCIM. */
  provisioned?: boolean;
  /** The groups the user last signed in with. */
  signInGroups?: string[];
  /** The groups an identity provider gives the user over SCIM. */
  scimGroups?: string[];
};

/** How often a caller may call: perSecond calls a second in bursts of up to burst; a perSecond of 0 is no limit. */
export type CallLimit = { perSecond: number; burst: number };

export interface LoginUserInfo {
  name: string;
  alias?: string;
  email?: string;
  createTime?: string;
  lastLoginTime?: string;
  disabled?: boolean;
  projects: UserProject[];
  platformPermissions?: PermissionBase[];
  projectPermissions?: Record<string, PermissionBase[]>;
}

export interface UserProject {
  name: string;
  alias?: string;
  owner: string;
  joinTime: string;
  roles?: NameAlias[];
}

export interface PermissionBase {
  name: string;
  alias?: string;
  resources?: string[];
  actions: string[];
  effect: string;
  createTime: string;
  updateTime: string;
}

export interface CloudShellPrepare {
  status: string;
  message?: string;
}
