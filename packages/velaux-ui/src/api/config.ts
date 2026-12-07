import type {
  CreateConfigDistribution,
  CreateConfigRequest,
  NamespacedName,
  UpdateConfigRequest,
  ProjectName,
} from '@velaux/data';
import { getDomain } from '../utils/common';

import { configs, configTemplates, project } from './productionLink';
import { get, post, put, rdelete } from './request';
import { deleteDistributionParams } from '../utils/configDistribution';

const baseURLOject = getDomain();
const base = baseURLOject.APIBASE;

export function listTemplates(projectName?: string) {
  let url = base + configTemplates;
  if (projectName) {
    url = base + project + '/' + projectName + '/config_templates';
  }
  return get(url, {}).then((res) => res);
}

export function detailTemplate(queryData: NamespacedName, projectName?: string) {
  let url = base + configTemplates + `/${queryData.name}`;
  if (projectName) {
    url = base + project + '/' + projectName + '/config_templates/' + queryData.name;
  }
  return get(url, {
    params: {
      namespace: queryData.namespace,
    },
  }).then((res) => res);
}

export function createConfig(data: CreateConfigRequest, projectName?: string) {
  let url = base + configs;
  if (projectName) {
    url = base + project + '/' + projectName + '/configs';
  }
  return post(url, data).then((res) => res);
}

export function updateConfig(name: string, data: UpdateConfigRequest, projectName?: string) {
  let url = base + configs + `/${name}`;
  if (projectName) {
    url = base + project + '/' + projectName + '/configs/' + name;
  }
  return put(url, data).then((res) => res);
}

export function getConfigs(template?: string, customError?: boolean) {
  const url = base + configs;
  return get(url, {
    params: { template: template ? template : '' },
    customError,
  }).then((res) => res);
}

export function detailConfig(name: string, projectName?: string) {
  let url = base + configs + `/${name}`;
  if (projectName) {
    url = base + project + '/' + projectName + '/configs/' + name;
  }
  return get(url, {}).then((res) => res);
}

export function deleteConfig(name: string, projectName?: string) {
  let url = base + configs + `/${name}`;
  if (projectName) {
    url = base + project + '/' + projectName + '/configs/' + name;
  }
  return rdelete(url, {}).then((res) => res);
}

export function getProjectConfigs(query: ProjectName & { template?: string; customError?: boolean }) {
  const urlPath = project + `/${query.projectName}/configs`;
  return get(urlPath, {
    params: query.template ? { template: query.template } : {},
    customError: query.customError,
  }).then((res) => res);
}

export function getProjectConfigDistributions(query: ProjectName & { customError?: boolean }) {
  const urlPath = project + `/${query.projectName}/distributions`;
  return get(urlPath, { customError: query.customError }).then((res) => res);
}

export function applyProjectConfigDistribution(
  projectName: string,
  params: CreateConfigDistribution,
  customError?: boolean
) {
  const urlPath = project + `/${projectName}/distributions`;
  return post(urlPath, params, customError).then((res) => res);
}

export function deleteProjectConfigDistribution(projectName: string, name: string, keepCopies = false) {
  const urlPath = project + `/${projectName}/distributions/${name}`;
  return rdelete(urlPath, deleteDistributionParams(keepCopies)).then((res) => res);
}

// listConfigSecrets lists the Secrets a config may read its properties from:
// the project's namespace's, or the system's for a shared config. The caller
// handles a refusal.
export function listConfigSecrets(projectName?: string) {
  const url = projectName ? base + project + `/${projectName}/config_secrets` : base + '/api/v1/config_secrets';
  return get(url, { customError: true }).then((res) => res);
}
