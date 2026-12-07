import { getBackendSrv, handleAPIError } from '../services/BackendService';
import { getDomain } from '../utils/common';
import { wantsCustomError } from './customError';

// rootConfig sends a call to the server the page came from, not the hub a
// portal serves the page under: sign-in belongs to whoever serves the page.
const rootConfig = () => ({ baseURL: getDomain().APIBASE });

export const rootPost = (url: string, params: any, customError?: boolean) =>
  getBackendSrv()
    .getAxiosInstance()
    .post(url, params, rootConfig())
    .then((res) => res && res.data)
    .catch((err) => {
      handleAPIError(err, wantsCustomError(params, customError));
    });

export const rootGet = (url: string) =>
  getBackendSrv()
    .getAxiosInstance()
    .get(url, rootConfig())
    .then((res) => res && res.data)
    .catch((err) => {
      handleAPIError(err, false);
    });

export const rootPut = (url: string, params: any) =>
  getBackendSrv()
    .getAxiosInstance()
    .put(url, params, rootConfig())
    .then((res) => res && res.data)
    .catch((err) => {
      handleAPIError(err, false);
    });

export const post = (url: string, params: any, customError?: boolean) => {
  return getBackendSrv()
    .getAxiosInstance()
    .post(url, params)
    .then((res) => {
      return res && res.data;
    })
    .catch((err) => {
      handleAPIError(err, wantsCustomError(params, customError));
    });
};

export const get = (url: string, params: any) => {
  return getBackendSrv()
    .getAxiosInstance()
    .get(url, params)
    .then((res) => {
      return res && res.data;
    })
    .catch((err) => {
      handleAPIError(err, wantsCustomError(params));
    });
};

export const rdelete = (url: string, params: any, customError?: boolean) => {
  return getBackendSrv()
    .getAxiosInstance()
    .delete(url, params)
    .then((res) => {
      return res && res.data;
    })
    .catch((err) => {
      handleAPIError(err, wantsCustomError(params, customError));
    });
};

export const put = (url: string, params: any, customError?: boolean) => {
  return getBackendSrv()
    .getAxiosInstance()
    .put(url, params)
    .then((res) => {
      return res && res.data;
    })
    .catch((err) => {
      handleAPIError(err, wantsCustomError(params, customError));
    });
};
