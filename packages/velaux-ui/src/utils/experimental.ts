let switchedOn: string[] = [];
let known: () => void;
const featuresKnown = new Promise<void>((resolve) => (known = resolve));

/** setExperimentalFeatures records the experimental features the server has switched on. */
export function setExperimentalFeatures(features?: string[]) {
  switchedOn = features || [];
  known();
}

/** whenExperimentalKnown resolves once the server has said which features are on. */
export function whenExperimentalKnown(): Promise<void> {
  return featuresKnown;
}

/** isExperimentalOn is whether an admin has switched feature on. */
export function isExperimentalOn(feature: string): boolean {
  return switchedOn.includes(feature);
}

/** ExperimentalReleases is releases on a Global Portal, with their watches and registries. */
export const ExperimentalReleases = 'releases';

/** ExperimentalFeature is an experimental feature as an admin sees it in settings. */
export interface ExperimentalFeature {
  name: string;
  label: string;
  description: string;
}

/** experimentalFeatures is each experimental feature an admin may switch on, as people see it. */
export const experimentalFeatures: ExperimentalFeature[] = [
  {
    name: ExperimentalReleases,
    label: 'Rollouts',
    description:
      'Stage definitions, addons and crates on the Global Portal, then deploy and promote them along a rollout path, with watches that stage new versions from a registry. Only hubs on KubeVela 1.12 or later are rolled out to.',
  },
];

/** offeredExperimental is each experimental feature this VelaUX was started with the feature gate for. */
export function offeredExperimental(available?: string[]): ExperimentalFeature[] {
  return experimentalFeatures.filter((f) => (available || []).includes(f.name));
}
