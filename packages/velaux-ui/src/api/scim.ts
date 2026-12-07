import type {
  CreateScimSecretRequest,
  CreateScimSecretResponse,
  ListScimSecretsResponse,
  ScimSettings,
  ScimSettingsResponse,
} from '@velaux/data';

import { scimSecrets, scimSettings } from './productionLink';
import { get, post, put, rdelete } from './request';

export function listScimSecrets() {
  return get(scimSecrets, {}).then((res: ListScimSecretsResponse) => res);
}

export function createScimSecret(params: CreateScimSecretRequest) {
  return post(scimSecrets, params).then((res: CreateScimSecretResponse) => res);
}

export function revokeScimSecret(id: string) {
  return rdelete(`${scimSecrets}/${id}`, {});
}

export function getScimSettings() {
  return get(scimSettings, {}).then((res: ScimSettingsResponse) => res);
}

export function updateScimSettings(params: ScimSettings) {
  return put(scimSettings, params).then((res: ScimSettingsResponse) => res);
}
