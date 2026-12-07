import type { ListTokenIntegrationsResponse, MachineAccess, TokenIntegration, TokenTestResult } from '@velaux/data';

import { get, post, put, rdelete } from './request';

const base = '/api/v1/token_integrations';

export function listTokenIntegrations() {
  return get(base, {}).then((res: ListTokenIntegrationsResponse) => res);
}

export function createTokenIntegration(params: TokenIntegration) {
  return post(base, params).then((res: TokenIntegration) => res);
}

export function updateTokenIntegration(params: TokenIntegration) {
  return put(`${base}/${params.name}`, params).then((res: TokenIntegration) => res);
}

export function deleteTokenIntegration(name: string) {
  return rdelete(`${base}/${name}`, {});
}

export function testToken(token: string) {
  return post(`${base}/test_token`, { token }).then((res: TokenTestResult) => res);
}

export function getMachineAccess() {
  return get(`${base}/machine_access`, {}).then((res: MachineAccess) => res);
}

export function updateMachineAccess(params: MachineAccess) {
  return put(`${base}/machine_access`, params).then((res: MachineAccess) => res);
}
