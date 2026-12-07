import type { AddonPlan, EnableAddonRequest } from '@velaux/data';
import { getDomain } from '../utils/common';

import { addons, addonRegistries, enabledAddon } from './productionLink';
import { post, get, rdelete, put } from './request';

const baseURLOject = getDomain();
const base = baseURLOject.MOCK || baseURLOject.APIBASE;

export function getAddonRegistriesList(params: any) {
  return get(base + addonRegistries, { params: params }).then((res) => res);
}

export function createAddonRegistry(params: any) {
  return post(base + addonRegistries, params);
}

export function deleteAddonRegistry(params: { name: string }) {
  return rdelete(base + addonRegistries + '/' + params.name, params).then((res) => res);
}

export function getAddonsList(params: any) {
  return get(base + addons, { params: params }).then((res) => res);
}

export function getAddonsDetails(params: { name: string; version?: string }) {
  const gurl = `${base + addons}/${params.name}`;
  return get(
    gurl,
    params.version
      ? {
          params: {
            version: params.version,
          },
        }
      : {}
  ).then((res) => res);
}

export function disableAddon(params: { name: string }) {
  const gurl = `${base + addons}/${params.name}/disable`;
  return post(gurl, params).then((res) => res);
}

export function enableAddon(params: EnableAddonRequest) {
  const gurl = `${base + addons}/${params.name}/enable`;
  const req: any = { args: params.properties, version: params.version };
  if (params.clusters) {
    req.clusters = params.clusters;
  }
  if (params.acknowledge?.length) {
    req.acknowledge = params.acknowledge;
  }
  return post(gurl, req).then((res) => res);
}

export function upgradeAddon(params: EnableAddonRequest) {
  const gurl = `${base + addons}/${params.name}/update`;
  const req: any = { args: params.properties, version: params.version };
  if (params.clusters) {
    req.clusters = params.clusters;
  }
  if (params.acknowledge?.length) {
    req.acknowledge = params.acknowledge;
  }
  return put(gurl, req).then((res) => res);
}

export function getAddonsStatus(params: { name: string }) {
  const gurl = `${base + addons}/${params.name}/status`;
  return get(gurl, params).then((res) => res);
}

export function getEnabledAddons(params: any) {
  return get(base + enabledAddon, params);
}

// planAddon is what enabling an addon with these values would install, with
// nothing installed.
export function planAddon(params: EnableAddonRequest): Promise<AddonPlan> {
  const gurl = `${base + addons}/${params.name}/plan`;
  return post(
    gurl,
    {
      args: params.properties,
      version: params.version,
      registryName: params.registry,
      acknowledge: params.acknowledge,
    },
    true
  ).then((res) => res);
}
