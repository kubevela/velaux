// Laying out long lists of a portal's hubs, and how old their answers are.

/** shownCount is how many of total hubs a list shows: up to max, all once opened, and never all but one. */
export function shownCount(total: number, max: number, open: boolean): number {
  return open || total <= max + 1 ? total : max;
}

type Labelled = { name: string; alias?: string; labels?: Record<string, string> };

/** groupHubs groups hubs by the label key, groups and hubs in name order, hubs without the label last. */
export function groupHubs<H extends Labelled>(hubs: H[], key: string): Array<{ value: string; hubs: H[] }> {
  const groups = new Map<string, H[]>();
  hubs.forEach((h) => {
    const v = (key && h.labels?.[key]) || '';
    groups.set(v, [...(groups.get(v) || []), h]);
  });
  const label = (h: H) => h.alias || h.name;
  return Array.from(groups.entries())
    .sort(([a], [b]) => (!a ? 1 : !b ? -1 : a.localeCompare(b)))
    .map(([value, hs]) => ({ value, hubs: hs.sort((a, b) => label(a).localeCompare(label(b))) }));
}

/** labelPairs is labels as key=value, in key order. */
export function labelPairs(labels?: Record<string, string>): string[] {
  return Object.keys(labels || {})
    .sort()
    .map((k) => `${k}=${labels![k]}`);
}

// Kubernetes label syntax: an optional DNS prefix, a name, and a value.
const labelKey =
  /^([a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*\/)?[A-Za-z0-9]([-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?$/;
const labelValue = /^([A-Za-z0-9]([-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?)?$/;

/** isLabelKey is whether key is a Kubernetes label key. */
export const isLabelKey = (key: string) => labelKey.test(key);

/** parseLabels reads key=value pairs into labels, or undefined if one is not a Kubernetes label. */
export function parseLabels(pairs: string[]): Record<string, string> | undefined {
  const out: Record<string, string> = {};
  for (const pair of pairs) {
    const at = pair.indexOf('=');
    const [k, v] = at < 0 ? [pair, undefined] : [pair.slice(0, at), pair.slice(at + 1)];
    if (v === undefined || !labelKey.test(k) || !labelValue.test(v)) {
      return undefined;
    }
    out[k] = v;
  }
  return out;
}

/** hasLabels is whether a hub holds every key=value pair chosen. */
export function hasLabels(hub: { labels?: Record<string, string> }, pairs: string[]): boolean {
  const own = labelPairs(hub.labels);
  return pairs.every((p) => own.includes(p));
}

/** oldestRead is when the oldest answer among hubs was read, in ms since the epoch. */
export function oldestRead(hubs: Array<{ readAt?: string }>): number | undefined {
  const times = hubs.filter((h) => h.readAt).map((h) => Date.parse(h.readAt!));
  return times.length ? Math.min(...times) : undefined;
}

/** ageText is how old an answer is, or empty while it is under a minute. */
export function ageText(ms: number): string {
  return ms < 60 * 1000 ? '' : `${Math.floor(ms / 60000)} min ago`;
}
