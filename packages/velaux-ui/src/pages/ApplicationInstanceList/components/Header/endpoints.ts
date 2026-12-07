import type { ApplicationDetail, EnvBinding } from '@velaux/data';

// endpointQueryKey names the environment whose service endpoints the header shows, or is undefined until both the
// application and its env binding have loaded. The header reloads its endpoints whenever the key changes.
export function endpointQueryKey(
  applicationDetail: ApplicationDetail | undefined,
  envbinding: EnvBinding | undefined,
  envName: string
): string | undefined {
  if (!applicationDetail || !applicationDetail.name || !envbinding) {
    return undefined;
  }
  return [
    applicationDetail.project?.name || '',
    applicationDetail.name,
    envName,
    envbinding.name,
    envbinding.appDeployName || '',
    envbinding.appDeployNamespace || '',
  ].join('/');
}
