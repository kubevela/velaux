import type { AddonRenderTrigger } from '@velaux/data';

// triggerText is what next renders an addon against the cluster, in the
// terms of the addon drawer.
export function triggerText(t: AddonRenderTrigger): string {
  const app = t.application ? `${t.application.namespace}/${t.application.name}` : '';
  switch (t.kind) {
    case 'AddonUpgrade':
      return 'Upgrade';
    case 'AddonEnableChangedParameters':
      return 'Saving changed properties';
    case 'ComponentChange':
      return `A change to the addon component of ${app}`;
    case 'ApplicationRestart':
      return `A workflow restart of ${app}`;
    case 'DefinitionChange':
      return `A definition change, as ${app} auto-updates`;
  }
  return t.kind;
}

// parametersText is the values an addon passes a crate, sorted, as the CLI
// writes them: provider=gcp, versioned=true.
export function parametersText(parameters?: Record<string, unknown>): string {
  return Object.keys(parameters || {})
    .sort()
    .map((k) => {
      const v = parameters?.[k];
      return `${k}=${typeof v === 'string' ? v : JSON.stringify(v)}`;
    })
    .join(', ');
}
