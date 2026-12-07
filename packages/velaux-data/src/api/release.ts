/** A change to stage on a Global Portal: a whole definition, as kubectl would apply it, or an addon or crate version. */
export interface StageReleaseRequest {
  object?: Record<string, unknown>;
  install?: StageInstall;
}

/** An addon or crate version to release: each hub pins it, pulling it from its own registry of that name. */
export interface StageInstall {
  kind: 'addon' | 'crate';
  name: string;
  version: string;
  registry: string;
  properties?: Record<string, unknown>;
}

export type ReleaseState = 'staged' | 'deployed' | 'done' | 'failed' | 'stopped';

export type ReleaseConflictKind = 'drift' | 'in-flight' | 'wont-apply';

/** A change staged on a Global Portal, deployed and promoted along its release path a step at a time. */
export interface Release {
  id: string;
  kind: string;
  type: string;
  name: string;
  version: string;
  spec?: Record<string, unknown>;
  state: ReleaseState;
  /** The step last deployed or promoted to, -1 while only staged. */
  step: number;
  steps: ReleaseStepStatus[];
  conflicts: ReleaseConflict[];
  stagedBy: string;
  /** The release watch that staged it, or whose version a person did. */
  watch?: string;
  createTime?: string;
  updateTime?: string;
}

/** A step as the release found it: its hubs and how each went, or would go before the step is reached. */
export interface ReleaseStepStatus {
  name: string;
  labels: string[];
  hubs: ReleaseHub[];
}

export interface ReleaseHub {
  hub: string;
  result?: 'created' | 'changed' | 'unchanged';
  differs?: string[];
  error?: string;
  /** Set once the release was applied, rather than checked, there. */
  applied?: boolean;
  by?: string;
  /** Why the hub is never released to: a KubeVela older than 1.12, or one not known yet. */
  skipped?: string;
}

/** Something that blocks a release until acknowledged. */
export interface ReleaseConflict {
  id: string;
  kind: ReleaseConflictKind;
  hub?: string;
  /** The step it blocks, or -1 for every step. */
  step: number;
  detail: string;
  acknowledgedBy?: string;
  acknowledgedAt?: string;
}

export interface ListReleasesResponse {
  releases: Release[];
}

/** An OCI registry a Global Portal watches for new versions; its credentials are never shown. */
export interface ArtifactRegistry {
  name: string;
  url: string;
  plainHTTP?: boolean;
  insecure?: boolean;
  hasCredentials: boolean;
  createTime?: string;
}

export interface CreateArtifactRegistryRequest {
  name: string;
  url: string;
  username?: string;
  password?: string;
  plainHTTP?: boolean;
  insecure?: boolean;
}

/** Watches an OCI repository and stages a release of each new addon or crate version. */
export interface ReleaseWatch {
  name: string;
  registry: string;
  repository: string;
  kind: 'addon' | 'crate';
  artifact: string;
  range?: string;
  hubRegistry: string;
  properties?: Record<string, unknown>;
  runAs: string;
  intervalSeconds: number;
  lastVersion?: string;
  lastRelease?: string;
  lastChecked?: string;
  lastError?: string;
}

export type CreateReleaseWatchRequest = Omit<
  ReleaseWatch,
  'lastVersion' | 'lastRelease' | 'lastChecked' | 'lastError' | 'repository' | 'intervalSeconds'
> & {
  repository?: string;
  intervalSeconds?: number;
};
