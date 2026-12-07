import type { ScimSecret, ScimSettings, ScimSettingsResponse, User } from '@velaux/data';

// maxLiveSecrets is how many SCIM secrets may work at once: two, so the
// identity provider can be moved to a new one before the old is revoked.
const maxLiveSecrets = 2;

// scimEndpoint is the SCIM base URL an identity provider is given for the VelaUX at origin.
export const scimEndpoint = (origin: string) => `${origin.replace(/\/+$/, '')}/scim/v2`;

// expiresAt is a secret's expiry, or undefined where it has none; Go writes none as the zero time.
const expiresAt = (s: ScimSecret) =>
  s.expiresAt && !s.expiresAt.startsWith('0001-') ? new Date(s.expiresAt) : undefined;

export const secretState = (s: ScimSecret, now: Date): 'live' | 'expired' => {
  const at = expiresAt(s);
  return at && at <= now ? 'expired' : 'live';
};

// secretsChanged is the window event fired when SCIM secrets are made or
// revoked, so whatever shows their expiry looks again.
export const secretsChanged = 'velaux:scim-secrets-changed';

// expiryWarningDays is how long before SCIM's last secret ends that admins are told.
export const expiryWarningDays = 14;

export type ScimExpiry = { state: 'ok' } | { state: 'soon' | 'ended'; endsAt: Date };

// scimExpiry is whether SCIM is about to stop, or has stopped, for want of a
// live secret: judged by the secret that lasts longest, so a rotation under
// way, with a newer secret in place, raises nothing.
export const scimExpiry = (secrets: ScimSecret[], now: Date): ScimExpiry => {
  if (secrets.length === 0) {
    return { state: 'ok' };
  }
  let last: Date | undefined;
  for (const s of secrets) {
    const at = expiresAt(s);
    if (!at) {
      return { state: 'ok' };
    }
    if (!last || at > last) {
      last = at;
    }
  }
  if (!last) {
    return { state: 'ok' };
  }
  if (last <= now) {
    return { state: 'ended', endsAt: last };
  }
  if (last.getTime() - now.getTime() <= expiryWarningDays * 86400000) {
    return { state: 'soon', endsAt: last };
  }
  return { state: 'ok' };
};

export const canGenerate = (secrets: ScimSecret[], now: Date) =>
  secrets.filter((s) => secretState(s, now) === 'live').length < maxLiveSecrets;

// expiryChoices are the lives a secret may be given, in days; 0 is never.
export const expiryChoices = [
  { label: 'Never', value: 0 },
  { label: '90 days', value: 90 },
  { label: '1 year', value: 365 },
];

export const expiresAtFor = (days: number, now: Date) =>
  days > 0 ? new Date(now.getTime() + days * 24 * 3600 * 1000).toISOString() : undefined;

export type UserGroup = { name: string; from: 'sign-in' | 'scim' | 'both' };

// userGroups is each of a user's groups, sign-in's first, and where it comes from.
export const userGroups = (u: Pick<User, 'name' | 'signInGroups' | 'scimGroups'>): UserGroup[] => {
  const signIn = u.signInGroups || [];
  const scim = u.scimGroups || [];
  return [
    ...signIn.map((name) => ({ name, from: scim.includes(name) ? ('both' as const) : ('sign-in' as const) })),
    ...scim.filter((name) => !signIn.includes(name)).map((name) => ({ name, from: 'scim' as const })),
  ];
};

// scimFields are the personal details SCIM may keep, by their SCIM attribute.
export const scimFields = [
  { field: 'givenName', label: 'Given name' },
  { field: 'familyName', label: 'Family name' },
  { field: 'formatted', label: 'Full name' },
  { field: 'title', label: 'Job title' },
  { field: 'department', label: 'Department' },
];

// onDeleteChoices are what a provider's delete leaves of a user, who is disabled either way.
export const onDeleteChoices = [
  { value: 'keep', label: 'Keep everything' },
  { value: 'clear', label: 'Clear personal details' },
  { value: 'mask', label: 'Mask who they were' },
];

const stores = (s: ScimSettings, field: string) => s.storeDetails && s.fields.includes(field);

export type Erasure = { field: string; label: string; users: number };

// erasures are the personal details saving next erases: each kept now, not
// kept next, and held by some user, with how many.
export const erasures = (now: ScimSettingsResponse, next: ScimSettings): Erasure[] =>
  scimFields
    .filter(({ field }) => stores(now, field) && !stores(next, field) && (now.held[field] || 0) > 0)
    .map(({ field, label }) => ({ field, label, users: now.held[field] }));
