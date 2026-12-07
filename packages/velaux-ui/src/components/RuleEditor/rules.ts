import type { PermissionAction, PermissionRule } from '@velaux/data';

/** DraftRule is a rule being edited, its resources as typed. */
export type DraftRule = { resources: string; actions: string[]; effect: string };

export const toDraft = (r: PermissionRule): DraftRule => ({
  resources: r.resources.join(', '),
  actions: r.actions,
  effect: r.effect || 'Allow',
});

export const fromDraft = (r: DraftRule): PermissionRule => ({
  resources: r.resources
    .split(/[\s,]+/)
    .map((s) => s.trim())
    .filter(Boolean),
  actions: r.actions,
  effect: r.effect === 'Deny' ? 'Deny' : undefined,
});

/** fromDrafts is each draft naming both resources and actions, as a rule. */
export const fromDrafts = (drafts: DraftRule[]) =>
  drafts.map(fromDraft).filter((r) => r.resources.length > 0 && r.actions.length > 0);

export const blankRule = (): DraftRule => ({
  resources: 'project:{projectName}/application:*',
  actions: ['list'],
  effect: 'Allow',
});

/** resourceType is a resource path without its names: project:shop/application:a is project/application. */
export const resourceType = (resource: string) =>
  resource
    .split('/')
    .map((part) => part.split(':')[0])
    .join('/');

/** actionsFor is * and every action routes check on resource's type. */
export function actionsFor(resource: string, known: PermissionAction[]): string[] {
  const type = resourceType(resource);
  const actions = new Set<string>();
  known.filter((k) => resourceType(k.resource) === type).forEach((k) => k.actions.forEach((a) => actions.add(a)));
  return ['*', ...Array.from(actions).sort()];
}
