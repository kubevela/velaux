import type { GrantSubject, PermissionRule } from '@velaux/data';

const kindLabels: Record<string, string> = {
  user: 'User',
  group: 'Group',
  serviceAccount: 'Service account',
  serviceKey: 'Key',
};

/** subjectLabel names who a set is granted to. */
export const subjectLabel = (s: GrantSubject) => `${kindLabels[s.kind] || s.kind} ${s.name}`;

/** projectLabel names where a grant applies. */
export const projectLabel = (project: string) => (project === '*' ? 'Every project' : project);

export { actionsFor, resourceType } from '../../components/RuleEditor/rules';

/** keptInOneProject is whether a grant in one project carries rule: only when every resource is on that project. */
export const keptInOneProject = (rule: PermissionRule) =>
  rule.resources.length > 0 &&
  rule.resources.every((r) => r === 'project:{projectName}' || r.startsWith('project:{projectName}/'));

/** ruleText is a rule's effect and actions. */
export const ruleText = (rule: PermissionRule) =>
  `${rule.effect === 'Deny' ? 'Deny' : 'Allow'} ${rule.actions.join(', ')}`;
