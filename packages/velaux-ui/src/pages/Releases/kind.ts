import type { Release } from '@velaux/data';

/** kindLabel is what a release is of: an addon, a crate, or a definition's type. */
export function kindLabel(r: Pick<Release, 'kind' | 'type'>): string {
  switch (r.kind) {
    case 'crate':
    case 'addon':
      return r.kind;
    default:
      return r.type;
  }
}
