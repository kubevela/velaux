import type {
  ClusterDetail,
  HubSettings,
  CreateHubRequest,
  Hub,
  ListHubsResponse,
  UpdateHubRequest,
  JoinToken,
  PortalTrust,
} from '@velaux/data';

import { getBackendSrv } from '../services/BackendService';
import { getDomain } from '../utils/common';
import { hubBase, whenServerMode } from '../utils/hubBase';

import { get, post, put, rdelete, rootGet } from './request';

const hubs = '/api/v1/hubs';

export function listHubs() {
  return get(hubs, {}).then((res: ListHubsResponse) => res);
}

export function createHub(params: CreateHubRequest) {
  return post(hubs, params).then((res: Hub) => res);
}

export function updateHub(name: string, params: UpdateHubRequest) {
  return put(`${hubs}/${name}`, params).then((res: Hub) => res);
}

export function deleteHub(name: string) {
  return rdelete(`${hubs}/${name}`, {});
}

let settings: Promise<HubSettings> | undefined;

/**
 * getHubSettings is how the portal lays out its hubs, read once per page load.
 * A hub served on its own has no portal to ask, and takes the default.
 */
export function getHubSettings(): Promise<HubSettings> {
  if (!settings) {
    settings = whenServerMode()
      .then((mode) => (mode === 'portal' || hubBase() !== '' ? rootGet('/api/v1/hub_settings') : undefined))
      .then((res: HubSettings | undefined) => res || { groupBy: 'region' });
  }
  return settings;
}

export function updateHubSettings(params: HubSettings) {
  return put('/api/v1/hub_settings', params).then((res: HubSettings | undefined) => {
    if (res) {
      settings = Promise.resolve(res);
    }
    return res;
  });
}

/** trustForHubs is what each hub's portal trust should hold for this portal. */
export function trustForHubs() {
  return get('/api/v1/hub_settings/trust', {}).then((res: PortalTrust) => res);
}

/** createJoinToken makes a token one hub may join the portal with, within the hour. */
export function createJoinToken() {
  return post('/api/v1/hubs/join_tokens', {}).then((res: JoinToken) => res);
}

/**
 * hubClusterDetail is one of a hub's clusters as that hub details it, read
 * through the portal as the signed-in user. A refusal is returned as error.
 */
export function hubClusterDetail(hub: string, cluster: string): Promise<{ cluster?: ClusterDetail; error?: string }> {
  return getBackendSrv()
    .getAxiosInstance()
    .get(`/hubs/${encodeURIComponent(hub)}/api/v1/clusters/${encodeURIComponent(cluster)}`, {
      baseURL: getDomain().APIBASE,
    })
    .then((res) => ({ cluster: res.data as ClusterDetail }))
    .catch((err) => ({ error: err?.response?.data?.Message || err?.message || 'the hub did not answer' }));
}
