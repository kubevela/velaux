import type { AddonRegistry } from '@velaux/data';

// experimentalRegistry is KubeVela's experimental addon catalog, a Helm
// repository published beside the official one.
export const experimentalRegistry: Pick<AddonRegistry, 'name' | 'helm'> = {
  name: 'experimental',
  helm: { url: 'https://kubevela.github.io/catalog/experimental' },
};

export type RegistryRow = {
  name: string;
  type: string;
  url: string;
  path: string;
  repo: string;
};

// registryRow is a registry as the management dialog lists it, read from
// whichever source the registry has.
export function registryRow(item: AddonRegistry): RegistryRow {
  const row: RegistryRow = { name: item.name, type: '', url: '', path: '', repo: '' };
  if (item.git) {
    row.url = item.git.url;
    row.path = item.git.path;
    row.type = 'Github';
  }
  if (item.gitee) {
    row.url = item.gitee.url;
    row.path = item.gitee.path;
    row.type = 'Gitee';
  }
  if (item.gitlab) {
    row.url = item.gitlab.url;
    row.path = item.gitlab.path;
    row.repo = item.gitlab.repo;
    row.type = 'Gitlab';
  }
  if (item.oss) {
    row.url = item.oss.end_point;
    row.path = item.oss.bucket ? `${item.oss.bucket}/${item.oss.path}` : item.oss.path;
    row.type = 'OSS';
  }
  if (item.helm) {
    row.url = item.helm.url;
    row.type = 'Helm';
  }
  return row;
}
