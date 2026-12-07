// An addon's installWith parameter chooses what installs its chart. Its options
// are shown with a logo: KubeVela's own, or the icon of the addon that brings
// the tool.

export interface InstallOption {
  value: string;
  label: string;
  // kubevela marks KubeVela itself, drawn with VelaUX's own logo.
  kubevela?: boolean;
  // icon is the icon of the addon that installs the tool.
  icon?: string;
}

// tools are the spellings of the GitOps tools the catalog's addons know, with
// the addon that installs each.
const tools: Record<string, { label: string; addon: string }> = {
  flux: { label: 'Flux', addon: 'fluxcd' },
  fluxcd: { label: 'Flux', addon: 'fluxcd' },
  argo: { label: 'Argo CD', addon: 'argocd' },
  argocd: { label: 'Argo CD', addon: 'argocd' },
};

export function isInstallWithField(jsonKey: string): boolean {
  return jsonKey.split('.').pop() === 'installWith';
}

// installOption is how one option shows; icons maps addon names to their icons.
export function installOption(value: string, label: string, icons: Record<string, string>): InstallOption {
  const v = value.toLowerCase();
  if (v === 'vela' || v === 'kubevela') {
    return { value, label: 'KubeVela', kubevela: true };
  }
  const tool = tools[v];
  const icon = icons[tool ? tool.addon : v];
  const option: InstallOption = { value, label: tool ? tool.label : label };
  if (icon) {
    option.icon = icon;
  }
  return option;
}
