import type { ApplicationBase } from './application';

/** A hub a portal serves. Its service key is never sent to the browser. */
export interface Hub {
  name: string;
  alias?: string;
  /** key=value pairs the portal groups and filters hubs by. */
  labels?: Record<string, string>;
  url: string;
  caBundle?: string;
  createTime?: string;
  updateTime?: string;
  health?: HubHealth;
  /** When the portal's key for the hub ends; the portal replaces it 30 days before. */
  keyExpiresAt?: string;
  /** The hub says its key has no end: one made before keys had one. Replace it. */
  keyNeverEnds?: boolean;
  /** Where the hub's portal trust differs from what this portal needs; fixed on the hub. */
  trustIssues?: string[];
  /** The hub's portal trust was read; a hub too old to say never is. */
  trustChecked?: boolean;
  /** The groups, one of which the hub requires of people the portal signs in, as last checked. */
  requiredGroups?: string[];
  /** The signed-in user is in none of the hub's required groups, so cannot enter it. */
  closed?: boolean;
}

export interface ListHubsResponse {
  hubs: Hub[];
}

export interface CreateHubRequest {
  name: string;
  alias?: string;
  labels?: Record<string, string>;
  url: string;
  caBundle?: string;
  /** A service key minted on that hub. */
  key: string;
}

/** An empty key keeps the one the hub has. */
export type UpdateHubRequest = Omit<CreateHubRequest, 'name' | 'key'> & { key?: string };

/** How a portal lays out its hubs. */
export interface HubSettings {
  /** The label key hubs are grouped by; empty groups none. */
  groupBy: string;
  /** The steps releases are deployed and promoted through, set on its own. */
  releasePath?: ReleaseStep[];
}

/** A step on a release path: the hubs carrying every one of its labels, key=value, that no earlier step took. */
export interface ReleaseStep {
  name: string;
  labels: string[];
}

/** What a portal last saw of a hub, from the hub's system info. */
export interface HubHealth {
  reachable: boolean;
  checkedAt?: string;
  /** When the hub was last reachable. */
  lastSeen?: string;
  kubeVelaVersion?: string;
  error?: string;
}

export interface HubPart {
  name: string;
  alias?: string;
  labels?: Record<string, string>;
  kubeVelaVersion?: string;
  /** How many items the hub gave. */
  count: number;
  /** Why the hub gave less than all, or nothing. */
  error?: string;
  /** When the hub gave this answer; the portal reuses recent answers. */
  readAt?: string;
  /** Still being read when the page was answered; the next page will have it. */
  pending?: boolean;
}

/** One page of a read across hubs among everything matching. */
export interface HubPageInfo {
  /** How many match, across the hubs that have answered; names, when ordered by name. */
  total: number;
  /** The cursor for the next page; absent on the last. */
  next?: string;
  /** Applications matching in each health, and all of them, before the health filter. */
  health?: Record<string, number>;
  /** The applications' own labels (key=value) to filter by. */
  labels?: string[];
}

export interface HubApplication {
  hub: string;
  hubAlias?: string;
  application: ApplicationBase;
  /** Each env the app runs in, with the clusters its targets name. */
  envClusters?: Record<string, string[]>;
}

export interface AllHubsApplicationsResponse {
  hubs: HubPart[];
  applications: HubApplication[];
  page?: HubPageInfo;
}

/** One item as its hub gave it. */
export interface HubItem<T = unknown> {
  hub: string;
  item: T;
}

/** One list read from every hub, as the signed-in user. */
export interface AllHubsListResponse<T = unknown> {
  hubs: HubPart[];
  items: Array<HubItem<T>>;
  /** Each name once, for a page grouped by name. */
  groups?: Array<HubGroup<T>>;
  page?: HubPageInfo;
}

/** One name across hubs: the item as the hubs holding its first version give it, without its spec, and each version. */
export interface HubGroup<T = unknown> {
  name: string;
  item: T;
  versions: HubVersion[];
}

/** One version of a name and the hubs holding it; differs is where it differs from the first, which most hubs hold. */
export interface HubVersion {
  id: string;
  hubs: string[];
  differs?: string[];
}

/** What one version of a name holds, and the hubs holding it. */
export interface HubVersionSpec {
  id: string;
  hubs: string[];
  spec: unknown;
}

/** A join token, shown this once. */
export interface JoinToken {
  token: string;
  expiresAt: string;
}
