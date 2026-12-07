import type {
  ArtifactRegistry,
  CreateArtifactRegistryRequest,
  CreateReleaseWatchRequest,
  HubSettings,
  ListReleasesResponse,
  Release,
  ReleaseStep,
  ReleaseWatch,
  StageReleaseRequest,
} from '@velaux/data';

import { get, post, put, rdelete } from './request';

const releases = '/api/v1/releases';

/** stageRelease keeps a change and checks it against every hub on the release path. */
export function stageRelease(req: StageReleaseRequest) {
  return post(releases, req).then((res: Release) => res);
}

export function listReleases() {
  return get(releases, {}).then((res: ListReleasesResponse) => res);
}

export function getRelease(id: string) {
  return get(`${releases}/${id}`, {}).then((res: Release) => res);
}

/** moveRelease deploys, promotes or stops a release. */
export function moveRelease(id: string, move: 'deploy' | 'promote' | 'stop') {
  return post(`${releases}/${id}/${move}`, {}).then((res: Release) => res);
}

export function acknowledgeConflict(id: string, conflict: string) {
  return post(`${releases}/${id}/conflicts/${conflict}/acknowledge`, {}).then((res: Release) => res);
}

export function updateReleasePath(steps: ReleaseStep[]) {
  return put('/api/v1/hub_settings/release_path', { steps }).then((res: HubSettings) => res);
}

const registries = '/api/v1/artifact_registries';
const watches = '/api/v1/release_watches';

export function listArtifactRegistries() {
  return get(registries, {}).then((res: { registries: ArtifactRegistry[] }) => res);
}

export function createArtifactRegistry(req: CreateArtifactRegistryRequest) {
  return post(registries, req).then((res: ArtifactRegistry) => res);
}

export function deleteArtifactRegistry(name: string) {
  return rdelete(`${registries}/${name}`, {}).then((res) => res);
}

export function listReleaseWatches() {
  return get(watches, {}).then((res: { watches: ReleaseWatch[] }) => res);
}

export function createReleaseWatch(req: CreateReleaseWatchRequest) {
  return post(watches, req).then((res: ReleaseWatch) => res);
}

export function deleteReleaseWatch(name: string) {
  return rdelete(`${watches}/${name}`, {}).then((res) => res);
}

/** checkReleaseWatch reads the watched repository now, staging its newest version if new. */
export function checkReleaseWatch(name: string) {
  return post(`${watches}/${name}/check`, {}).then((res: ReleaseWatch) => res);
}

/** stageWatchedVersion stages one version the watched repository holds, as the caller. */
export function stageWatchedVersion(name: string, version: string) {
  return post(`${watches}/${name}/stage`, { version }).then((res: Release) => res);
}
