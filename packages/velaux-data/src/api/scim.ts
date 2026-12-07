/** A secret an identity provider sends to provision users and groups over SCIM; only its hash is kept. */
export interface ScimSecret {
  id: string;
  creator: string;
  createTime: string;
  expiresAt?: string;
  lastUsedAt?: string;
  lastUsedFrom?: string;
}

export interface ListScimSecretsResponse {
  secrets: ScimSecret[];
  /** A hub that takes people and groups from its Global Portal, so the portal is provisioned instead. */
  behindPortal?: boolean;
}

export interface CreateScimSecretRequest {
  expiresAt?: string;
}

/** Carries the secret itself, the only time it is shown. */
export interface CreateScimSecretResponse extends ScimSecret {
  secret: string;
}

/** What SCIM keeps of the people it provisions, and what becomes of them when the provider deletes them. */
export interface ScimSettings {
  /** Lets SCIM keep the personal details in fields; off, it keeps none. */
  storeDetails: boolean;
  /** Any of givenName, familyName, formatted, title and department. */
  fields: string[];
  /** keep, clear or mask. */
  onDelete: string;
}

export interface ScimSettingsResponse extends ScimSettings {
  /** How many users hold each personal detail. */
  held: Record<string, number>;
  /** After an update, how many users each field was erased from. */
  erased?: Record<string, number>;
}
