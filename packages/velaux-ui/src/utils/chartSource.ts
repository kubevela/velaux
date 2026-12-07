// `+ui:optionsFrom=chart:<repoURL>/<chart>` offers a chart's published
// versions for a version parameter, read from the repository's index.yaml
// through VelaUX's chart versions endpoint. The value stays free text, for a
// range such as ~1.16.0; an OCI repository has no index, so it offers none.

export const chartPrefix = 'chart:';

export interface ChartSource {
  repoURL: string;
  chart: string;
  // listable is true for an http or https repository, which has an index.
  listable: boolean;
}

export function chartSource(source?: string): ChartSource | undefined {
  if (!source || !source.startsWith(chartPrefix)) {
    return undefined;
  }
  const url = source.substring(chartPrefix.length);
  const m = /^((?:https?|oci):\/\/[^/]+(?:\/.*)?)\/([^/]+)$/.exec(url);
  if (!m) {
    return undefined;
  }
  return { repoURL: m[1], chart: m[2], listable: !url.startsWith('oci://') };
}

// versionOptions are the versions to offer: what is typed first when it is
// not one of them, then the published ones, each once: releases newest first,
// then pre-releases newest first.
export function versionOptions(versions: Array<{ version: string }>, typed: string): string[] {
  const seen = new Set<string>();
  const published = versions
    .map((v) => v.version)
    .filter((v) => !seen.has(v) && seen.add(v))
    .sort((a, b) => Number(isPreRelease(a)) - Number(isPreRelease(b)) || compareVersions(b, a));
  return typed && !seen.has(typed) ? [typed, ...published] : published;
}

function isPreRelease(v: string): boolean {
  return v.replace(/^v/, '').includes('-');
}

// compareVersions orders semantic versions by their numbers, a leading v
// ignored; a pre-release sorts below its release.
function compareVersions(a: string, b: string): number {
  const parse = (v: string) => {
    const [core, pre] = v.replace(/^v/, '').split('-', 2);
    return { nums: core.split('.').map((n) => parseInt(n, 10) || 0), pre };
  };
  const x = parse(a);
  const y = parse(b);
  for (let i = 0; i < Math.max(x.nums.length, y.nums.length); i++) {
    const d = (x.nums[i] || 0) - (y.nums[i] || 0);
    if (d !== 0) {
      return d;
    }
  }
  if (x.pre === y.pre) {
    return 0;
  }
  if (!x.pre) {
    return 1;
  }
  if (!y.pre) {
    return -1;
  }
  return x.pre < y.pre ? -1 : 1;
}

// matchingVersions are the versions a version field offers for what it holds:
// every one while it holds a published version or nothing, else what is typed
// first, then the versions containing it.
export function matchingVersions(versions: string[], typed?: string): string[] {
  if (!typed || versions.includes(typed)) {
    return versions;
  }
  return [typed, ...versions.filter((v) => v.includes(typed))];
}
