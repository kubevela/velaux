import type {
  CreateServiceKeyRequest,
  CreateServiceKeyResponse,
  ListServiceKeysResponse,
  PortalTrust,
} from '@velaux/data';

import { serviceKeys } from './productionLink';
import { get, post, put, rdelete } from './request';

export function listServiceKeys() {
  return get(serviceKeys, {}).then((res: ListServiceKeysResponse) => res);
}

export function createServiceKey(params: CreateServiceKeyRequest) {
  return post(serviceKeys, params).then((res: CreateServiceKeyResponse) => res);
}

export function revokeServiceKey(id: string) {
  return rdelete(`${serviceKeys}/${id}`, {});
}

export function getPortalTrust() {
  return get('/api/v1/portal_trust', {}).then((res: PortalTrust) => res);
}

export function updatePortalTrust(params: PortalTrust) {
  return put('/api/v1/portal_trust', params).then((res: PortalTrust) => res);
}
