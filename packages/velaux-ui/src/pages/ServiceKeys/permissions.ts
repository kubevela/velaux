import type { PermissionRule, PermissionSet } from '@velaux/data';

// KeysOff is which kinds of key are switched off here.
export type KeysOff = { personalKeysOff?: boolean; serviceKeysOff?: boolean };

// keySets are the built-in sets made for keys, with their aliases, in the
// order they are offered.
const keySets: Record<string, string> = {
  'applications-read': 'Applications (read)',
  'projects-read': 'Projects (read)',
  'clusters-read': 'Clusters (read)',
  'definitions-read': 'Definitions (read)',
  'addons-read': 'Addons (read)',
  'definitions-write': 'Definitions (roll out)',
  'hubs-read': 'Hubs (read)',
  'hubs-write': 'Hubs (add and edit)',
  'hubs-delete': 'Hubs (remove)',
  'hubs-join': 'Hubs (join tokens)',
};

// onPortalOnly are the sets only a Global Portal's keys may hold.
const onPortalOnly = (name: string) => name.startsWith('hubs-') && name in keySets;

// keySetLabel names a set a key or rule is held to: its alias, or its name.
export const keySetLabel = (sets: PermissionSet[], name: string) =>
  sets.find((s) => s.name === name)?.alias || keySets[name] || name;

// keySetChoices is the sets a key or rule made here may be held to: the
// built-in key sets, which anyone making a key may choose, then the rest of
// sets by name.
export const keySetChoices = (sets: PermissionSet[], portal: boolean) => {
  const builtIn = Object.keys(keySets).filter((name) => portal || !onPortalOnly(name));
  const rest = sets
    .map((s) => s.name)
    .filter((name) => !(name in keySets))
    .sort((a, b) => a.localeCompare(b));
  return [...builtIn, ...rest].map((value) => ({ value, label: keySetLabel(sets, value) }));
};

// heldToText names what a key or rule is held to: its sets, and how many
// rules of its own it has.
export const heldToText = (sets: PermissionSet[], names: string[], rules: PermissionRule[]) => {
  const own = rules.length ? `${rules.length} rule${rules.length === 1 ? '' : 's'} of its own` : '';
  const named = names.map((n) => keySetLabel(sets, n)).join(', ');
  return named && own ? `${named}, and ${own}` : named || own;
};

// keyKinds is the kinds of key that may be made, the ordinary ones first: a
// personal or service key where its kind is not off, then a portal key. A
// portal key acts for whoever the portal proves, so only on a hub, and only
// for whoever may set the portal trust. It is offered on any such hub, as one
// is minted before a Global Portal adds the hub.
export const keyKinds = (portal: boolean, mayTrust: boolean, off: KeysOff = {}) =>
  [
    off.personalKeysOff ? '' : 'personal',
    off.serviceKeysOff ? '' : 'service',
    !portal && mayTrust ? 'portal' : '',
  ].filter((k) => k);
