import type {
  EffectivePermissions,
  GrantSubject,
  ListGrantsResponse,
  ListPermissionActionsResponse,
  ListPermissionSetsResponse,
  PermissionSet,
  PermissionSetGrant,
  PermissionSetRequest,
} from '@velaux/data';

import { get, post, put, rdelete } from './request';

const sets = '/api/v1/permission_sets';

/** listPermissionSets is every set; with a project, as listed for granting in it. */
export function listPermissionSets(project?: string) {
  return get(sets, { params: project ? { project } : {} }).then((res: ListPermissionSetsResponse) => res);
}

export function createPermissionSet(params: PermissionSetRequest) {
  return post(sets, params).then((res: PermissionSet) => res);
}

export function updatePermissionSet(params: PermissionSetRequest) {
  return put(`${sets}/${params.name}`, params).then((res: PermissionSet) => res);
}

export function deletePermissionSet(name: string) {
  return rdelete(`${sets}/${name}`, {});
}

/** listGrants is a set's grants; with a project, only those in it. */
export function listGrants(set: string, project?: string) {
  return get(`${sets}/${set}/grants`, { params: project ? { project } : {} }).then((res: ListGrantsResponse) => res);
}

/** grant gives set to subject in project, or in every project with *. */
export function grant(set: string, project: string, subject: GrantSubject) {
  return post(`${sets}/${set}/grants?project=${encodeURIComponent(project)}`, { subject }).then(
    (res: PermissionSetGrant) => res
  );
}

/** revoke removes a grant; with a project, only one in that project. */
export function revoke(set: string, id: string, project?: string) {
  const q = project ? `?project=${encodeURIComponent(project)}` : '';
  return rdelete(`${sets}/${set}/grants/${id}${q}`, {});
}

export function listProjectGrants(project: string) {
  return get(`/api/v1/projects/${project}/permission_sets`, {}).then((res: ListGrantsResponse) => res);
}

export function listPermissionActions() {
  return get('/api/v1/permission_actions', {}).then((res: ListPermissionActionsResponse) => res);
}

export function effectivePermissions(subject: GrantSubject, project?: string) {
  return get('/api/v1/effective_permissions', { params: { ...subject, ...(project ? { project } : {}) } }).then(
    (res: EffectivePermissions) => res
  );
}
