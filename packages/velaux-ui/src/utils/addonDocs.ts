// The registries kubevela.io publishes addon pages for: the default catalog
// registry and its experimental one.
const catalogRegistries = ['KubeVela', 'experimental'];

// addonDocsURL is the addon's page in the Addon Catalog on kubevela.io, built
// from its docs/, or undefined for an addon from any other registry.
export function addonDocsURL(name: string, registry?: string): string | undefined {
  if (!name || !registry || !catalogRegistries.includes(registry)) {
    return undefined;
  }
  return `https://kubevela.io/addons/catalog/${encodeURIComponent(name)}/`;
}
