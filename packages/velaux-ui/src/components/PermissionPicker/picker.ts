import type { PermissionAction, PermissionRule } from '@velaux/data';

/** ResourceNode is a resource the picker shows, with those nested under it. */
export type ResourceNode = {
  path: string;
  label: string;
  actions: string[];
  implies: Record<string, string[]>;
  children: ResourceNode[];
};

/** Choice is what the picker holds: the actions ticked on each resource, and the projects picked; none is every project. */
export type Choice = { actions: Record<string, string[]>; projects: string[] };

const projectPart = 'project:{projectName}';

const plural = (word: string) =>
  /[^aeiou]y$/.test(word) ? word.slice(0, -1) + 'ies' : /(s|x|ch|sh)$/.test(word) ? word + 'es' : word + 's';

// names are resources named as the UI names them, where their type reads otherwise.
const names: Record<string, string> = {
  cloudshell: 'Cloud Shell',
  defkit: 'DefKit',
  envBinding: 'Environments',
  managePlugin: 'Plugins',
  projectUser: 'Members',
  query: 'VelaQL queries',
  record: 'Runs',
};

/** labelOf names a resource from the last part of its path: targets is Targets, projectUser is Members. */
export const labelOf = (path: string) => {
  const parts = path.split('/');
  const type = parts[parts.length - 1].split(':')[0];
  if (names[type]) {
    return names[type];
  }
  const words = type
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .toLowerCase()
    .split(' ');
  words[words.length - 1] = plural(words[words.length - 1]);
  const label = words.join(' ');
  return label.charAt(0).toUpperCase() + label.slice(1);
};

/** resourceTree nests each resource under the nearest resource its path is below. */
export function resourceTree(known: PermissionAction[]): ResourceNode[] {
  const nodes = new Map<string, ResourceNode>();
  known.forEach((k) =>
    nodes.set(k.resource, {
      path: k.resource,
      label: labelOf(k.resource),
      actions: k.actions,
      implies: k.implies || {},
      children: [],
    })
  );
  const roots: ResourceNode[] = [];
  nodes.forEach((node) => {
    const parts = node.path.split('/');
    let parent: ResourceNode | undefined;
    for (let n = parts.length - 1; n > 0 && !parent; n--) {
      parent = nodes.get(parts.slice(0, n).join('/'));
    }
    (parent ? parent.children : roots).push(node);
  });
  const sort = (list: ResourceNode[]) => {
    list.sort((a, b) => a.label.localeCompare(b.label));
    list.forEach((n) => sort(n.children));
    return list;
  };
  return sort(roots);
}

/** ruleResource is a resource's path as a rule names all of it: every name is *, the project {projectName}. */
const ruleResource = (path: string) =>
  path
    .split('/')
    .map((part) => {
      const [type, name] = part.split(':');
      return type === 'project' && name === '{projectName}' ? part : `${type}:*`;
    })
    .join('/');

/** pickerRules is a rule for each resource with actions ticked, in the projects picked or every one. */
export function pickerRules(choice: Choice): PermissionRule[] {
  const projects = [...choice.projects].sort();
  return Object.keys(choice.actions)
    .filter((path) => choice.actions[path].length > 0)
    .map((path) => ({ path, resource: ruleResource(path) }))
    .sort((a, b) => a.resource.localeCompare(b.resource))
    .map(({ path, resource }) => ({
      resources:
        projects.length && resource.startsWith(projectPart)
          ? projects.map((p) => resource.replace(projectPart, `project:${p}`))
          : [resource],
      actions: [...choice.actions[path]].sort(),
    }));
}

/** readChoice is rules as the picker would show them, or undefined where it cannot: a deny, a named resource below a project, or projects differing between rules. */
export function readChoice(rules: PermissionRule[], known: PermissionAction[]): Choice | undefined {
  const paths = new Map(known.map((k) => [ruleResource(k.resource), k.resource]));
  const choice: Choice = { actions: {}, projects: [] };
  let projects: string | undefined;
  for (const rule of rules) {
    if (rule.effect && rule.effect !== 'Allow') {
      return undefined;
    }
    let path: string | undefined;
    const named = new Set<string>();
    let everyProject = false;
    for (const resource of rule.resources) {
      let general = resource;
      const m = resource.match(/^project:([^/]+)(\/.*)?$/);
      if (m) {
        if (m[1] === '{projectName}' || m[1] === '*') {
          everyProject = true;
        } else {
          named.add(m[1]);
        }
        general = projectPart + (m[2] || '');
      }
      const p = paths.get(general);
      if (!p || (path && p !== path)) {
        return undefined;
      }
      path = p;
    }
    if (
      !path ||
      choice.actions[path] ||
      (everyProject && named.size) ||
      (named.size && named.size !== rule.resources.length)
    ) {
      return undefined;
    }
    if (path.startsWith(projectPart)) {
      const these = Array.from(named).sort().join(',');
      if (projects !== undefined && projects !== these) {
        return undefined;
      }
      projects = these;
    }
    choice.actions[path] = [...rule.actions].sort();
  }
  choice.projects = projects ? projects.split(',') : [];
  return choice;
}

/** mergeKnown is every resource any of the lists names, with every action any of them gives it. */
export function mergeKnown(lists: PermissionAction[][]): PermissionAction[] {
  const merged = new Map<string, { actions: Set<string>; implies: Record<string, string[]> }>();
  lists.flat().forEach((k) => {
    const m = merged.get(k.resource) || { actions: new Set<string>(), implies: {} };
    k.actions.forEach((a) => m.actions.add(a));
    Object.assign(m.implies, k.implies || {});
    merged.set(k.resource, m);
  });
  return Array.from(merged.keys())
    .sort()
    .map((resource) => {
      const m = merged.get(resource)!;
      return { resource, actions: Array.from(m.actions).sort(), implies: m.implies };
    });
}

// groups is the group each top-level resource is shown in; any other is in Other.
const groups: Array<{ name: string; types: string[] }> = [
  { name: 'Delivery', types: ['project', 'sharedWorkflow', 'release', 'releaseWatch'] },
  {
    name: 'Platform',
    types: [
      'cluster',
      'target',
      'hub',
      'addon',
      'addonRegistry',
      'definition',
      'defkit',
      'package',
      'config',
      'configTemplate',
      'artifactRegistry',
      'cloudshell',
      'managePlugin',
      'systemSetting',
    ],
  },
  { name: 'Access', types: ['user', 'role', 'permission', 'permissionSet', 'serviceKey', 'tokenIntegration'] },
];

/** ResourceGroup is top-level resources shown under one heading. */
export type ResourceGroup = { name: string; nodes: ResourceNode[] };

/** groupTree puts each top-level resource under its group, leaving out groups with none. */
export function groupTree(tree: ResourceNode[]): ResourceGroup[] {
  const typeOf = (n: ResourceNode) => n.path.split('/')[0].split(':')[0];
  const out = groups.map((g) => ({ name: g.name, nodes: tree.filter((n) => g.types.includes(typeOf(n))) }));
  const known = new Set(groups.flatMap((g) => g.types));
  out.push({ name: 'Other', nodes: tree.filter((n) => !known.has(typeOf(n))) });
  return out.filter((g) => g.nodes.length > 0);
}

/** filterTree is the rows whose name holds text, whatever its case, with the rows above them and everything below. */
export function filterTree(tree: ResourceNode[], text: string): ResourceNode[] {
  const want = text.trim().toLowerCase();
  if (!want) {
    return tree;
  }
  return tree.flatMap((n) => {
    if (n.label.toLowerCase().includes(want)) {
      return [n];
    }
    const children = filterTree(n.children, want);
    return children.length ? [{ ...n, children }] : [];
  });
}

/** Level is how much a resource is granted: a named level, custom actions, or nothing. */
export type Level = 'none' | 'read' | 'write' | 'manage' | 'custom';

// readActions are what Read grants where a resource has them; Write adds writeActions.
const readActions = ['list', 'detail', 'status', 'health'];
const writeActions = ['create', 'update', 'apply'];

/** levelActions is the actions a level grants on a resource: Manage is every action. */
export function levelActions(node: ResourceNode, level: Level): string[] {
  if (level === 'manage') {
    return ['*'];
  }
  const wanted = level === 'read' ? readActions : level === 'write' ? [...readActions, ...writeActions] : [];
  return node.actions.filter((a) => wanted.includes(a)).sort();
}

/** levelsFor is the named levels a resource offers, leaving out any that grants nothing or the same as the one before. */
export function levelsFor(node: ResourceNode): Level[] {
  const out: Level[] = [];
  let last = '';
  for (const level of ['read', 'write'] as Level[]) {
    const actions = levelActions(node, level).join(',');
    if (actions && actions !== last) {
      out.push(level);
    }
    last = actions;
  }
  return [...out, 'manage'];
}

/** levelOf is the level the actions ticked on a resource amount to. */
export function levelOf(node: ResourceNode, actions: string[]): Level {
  if (actions.length === 0) {
    return 'none';
  }
  const ticked = [...actions].sort().join(',');
  return (
    (['manage', 'write', 'read'] as Level[]).find(
      (l) => levelsFor(node).includes(l) && levelActions(node, l).join(',') === ticked
    ) || 'custom'
  );
}
