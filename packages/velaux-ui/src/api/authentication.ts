import {
  authenticationAdminConfigured,
  authenticationDexConfig,
  authenticationInitAdmin,
  authenticationLogin,
  authenticationLoginType,
  authenticationLogout,
  authenticationSystemInfo,
  authenticationUserInfo,
} from './productionLink';
import { get, put, rootGet, rootPost, rootPut } from './request';

export function loginSSO(params: { code: string }) {
  const url = authenticationLogin;
  return rootPost(url, { ...params }, true).then((res) => res);
}

export function loginLocal(params: { username: string; password: string }) {
  const url = authenticationLogin;
  return rootPost(url, { ...params }, true).then((res) => res);
}

export function logout() {
  return rootPost(authenticationLogout, {}, true);
}

export function getDexConfig() {
  const url = authenticationDexConfig;
  return get(url, {}).then((res) => res);
}

// signInDexConfig is the Dex config of whoever serves the sign-in page.
export function signInDexConfig() {
  return rootGet(authenticationDexConfig).then((res) => res);
}

export function getLoginType() {
  const url = authenticationLoginType;
  return get(url, {}).then((res) => res);
}

// signInLoginType is how whoever serves the sign-in page signs users in.
export function signInLoginType() {
  return rootGet(authenticationLoginType).then((res) => res);
}

export function updateSystemInfo(params: { enableCollection: boolean; loginType: string }) {
  const url = authenticationSystemInfo;
  return put(url, params).then((res) => res);
}

export function getLoginUserInfo() {
  const url = authenticationUserInfo;
  return get(url, {}).then((res) => res);
}

export function isAdminConfigured() {
  const url = authenticationAdminConfigured;
  return rootGet(url).then((res) => res);
}

export function initAdmin(params: { name: string; password: string; email: string }) {
  const url = authenticationInitAdmin;
  return rootPut(url, params).then((res) => res);
}
