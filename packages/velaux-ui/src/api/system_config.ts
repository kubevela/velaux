import type { UpdateSystemInfo } from '@velaux/data';
import { getDomain } from '../utils/common';

import { get, put } from './request';
const domainObj = getDomain();
export const baseURL = domainObj.APIBASE || domainObj.MOCK;

export function loadSystemInfo() {
  const url = `/api/v1/system_info`;
  return get(url, {});
}

export function updateSystemInfo(params: UpdateSystemInfo) {
  const url = `/api/v1/system_info`;
  return put(url, params, true);
}

/** setExperimentalFeature switches one experimental feature on or off. */
export function setExperimentalFeature(feature: string, enabled: boolean) {
  return put(`/api/v1/system_info/experimental_features/${feature}`, { enabled });
}

// setPasswordSignIn allows or stops password sign-in under SSO by dex;
// stopping it with endSessions signs out everyone signed in with a password.
export function setPasswordSignIn(params: { allowed: boolean; endSessions: boolean }) {
  return put(`/api/v1/system_info/password_sign_in`, params, true);
}
