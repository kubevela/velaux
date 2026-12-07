import type { AddonUpgradeCheck } from '@velaux/data';

// allAccepted reports whether every boundary an upgrade crosses is accepted.
export function allAccepted(check: AddonUpgradeCheck, accepted: string[]): boolean {
  return check.boundaries.length > 0 && check.boundaries.every((b) => accepted.includes(b.name));
}
