import type { Config } from '@velaux/data';

const distributableTemplates = ['image-registry', 'helm-repository', 'tls-certificate'];

// needsDistribution is whether a config just created must be distributed from
// its project's summary before it is used: a legacy project config of a
// template that is distributed to targets. A global config is not distributed
// from a project, and a Config is rendered by the controller.
export function needsDistribution(template: string, created: Config, project?: string): boolean {
  return !!project && !!created.legacy && distributableTemplates.includes(template);
}
