// `+ui:optionsFrom=configs:<template>[,<template>...][;scope=<scope>]` offers
// the Configs made from any of the named ConfigTemplates, read from the scope.
const configsPrefix = 'configs:';

type Named = { name: string; alias?: string };

// ConfigScope is where a configs source reads its Configs: namespace (the
// project's, distributed to the application's targets once picked), project
// (the project's) or shared (the system's, for steps reading them server-side).
export type ConfigScope = 'namespace' | 'project' | 'shared';

const scopes: ConfigScope[] = ['namespace', 'project', 'shared'];

function parts(source: string): string[] {
  if (!source.startsWith(configsPrefix)) {
    return [];
  }
  return source
    .substring(configsPrefix.length)
    .split(';')
    .map((p) => p.trim());
}

// configTemplates are the ConfigTemplates a configs source names.
export function configTemplates(source: string): string[] {
  const [templates = ''] = parts(source);
  return templates
    .split(',')
    .map((t) => t.trim())
    .filter((t) => t !== '');
}

// listedTemplates are the templates a configs source lists Configs of, one list
// each, or a single list of every Config (undefined) when it names none.
export function listedTemplates(source: string): Array<string | undefined> {
  const templates = configTemplates(source);
  return templates.length > 0 ? templates : [undefined];
}

// creatableTemplates are the templates a new Config may be made from: those the
// source names, or any (undefined) when it names none.
export function creatableTemplates(source: string): string[] | undefined {
  const templates = configTemplates(source);
  return templates.length > 0 ? templates : undefined;
}

// listedConfig is whether a value names one of the Configs offered, rather than
// a Secret typed by hand.
export function listedConfig(value: unknown, options: Array<{ value: string }>): boolean {
  return typeof value === 'string' && value !== '' && options.some((o) => o.value === value);
}

// configScope is the scope a configs source names, namespace when it names
// none it knows.
export function configScope(source: string): ConfigScope {
  for (const p of parts(source).slice(1)) {
    const [key, value] = p.split('=').map((s) => s.trim());
    if (key === 'scope' && scopes.includes(value as ConfigScope)) {
      return value as ConfigScope;
    }
  }
  return 'namespace';
}

// configList is where a scope's Configs are listed: the project's for the
// namespace and project scopes, the shared ones otherwise or with no project.
export function configList(scope: ConfigScope, project?: string): { project?: string } {
  return scope !== 'shared' && project ? { project } : {};
}

// mergeConfigs lists each Config once, in the order its template was named.
export function mergeConfigs(lists: Named[][]): Named[] {
  const seen = new Set<string>();
  const merged: Named[] = [];
  lists.forEach((list) =>
    list.forEach((c) => {
      if (!seen.has(c.name)) {
        seen.add(c.name);
        merged.push(c);
      }
    })
  );
  return merged;
}

// namedTemplates are the templates a new Config may be made from: those named,
// in the order named, or every one when none are.
export function namedTemplates<T extends { name: string }>(templates: T[], names?: string[]): T[] {
  if (!names) {
    return templates;
  }
  return names.flatMap((n) => templates.filter((t) => t.name === n));
}

// ownConfigs drops the shared Configs a project's list carries beside its own,
// which an application's namespace does not hold.
export function ownConfigs<T extends { shared?: boolean }>(list: T[]): T[] {
  return list.filter((c) => !c.shared);
}

// addonTemplate is the template a configs source names that an addon being
// enabled ships and the cluster lacks: its Configs cannot be made yet, so the
// Secret is made from the addon's own copy.
export function addonTemplate<T extends { name: string; installed: boolean }>(
  source: string,
  shipped: T[]
): T | undefined {
  const named = configTemplates(source);
  return shipped.find((t) => named.includes(t.name) && !t.installed);
}
