import type { LoginUserInfo } from '@velaux/data';

import { checkPermission } from './permission';
import type { ResourceAction } from './permission';

/**
 * A page refused as a whole: the hub refuses who is signed in, with its own
 * message, or the page's menu names a read the user does not hold.
 */
export type PageRefusal = { kind: 'hub'; message: string } | { kind: 'page'; label: string };

type RefusalMenu = { label: string; relatedRoute?: (string | RegExp)[]; permission?: ResourceAction };

const userInfoPath = '/api/v1/auth/user_info';

// identityRefusals are the codes a hub refuses who is signed in with: their
// login provider (26018), a name of its own (26020), a CI job's account
// (26023), or their groups (26025).
const identityRefusals = [26018, 26020, 26023, 26025];

let hubMessage: string | undefined;
const listeners: (() => void)[] = [];

/**
 * noteRefusedRead records a refused read. Only the hub refusing who is signed
 * in, by one of its identity codes or by refusing to say who they are, refuses
 * every page; any other refusal is left to its toast.
 */
export function noteRefusedRead(url: string, status: number, data?: { BusinessCode?: number; Message?: string }) {
  const identity = data?.BusinessCode !== undefined && identityRefusals.includes(data.BusinessCode);
  if (status !== 403 || !(identity || url.split('?')[0].endsWith(userInfoPath))) {
    return;
  }
  if (hubMessage !== undefined) {
    return;
  }
  hubMessage = data?.Message || 'This hub refuses you.';
  listeners.forEach((l) => l());
}

/** hubRefused is whether the hub this page is on refuses who is signed in. */
export function hubRefused(): boolean {
  return hubMessage !== undefined;
}

/** onHubRefused calls listener when the hub refuses who is signed in, and returns its removal. */
export function onHubRefused(listener: () => void): () => void {
  listeners.push(listener);
  return () => {
    const i = listeners.indexOf(listener);
    if (i >= 0) {
      listeners.splice(i, 1);
    }
  };
}

/** resetHubRefusal forgets the hub's refusal. */
export function resetHubRefusal() {
  hubMessage = undefined;
}

/**
 * pageRefusal is why the page at path is refused as a whole, or undefined if
 * it is not. A page whose menu names no permission, or one opened before the
 * user is known, is never refused here.
 */
export function pageRefusal(menus: RefusalMenu[], path: string, user?: LoginUserInfo): PageRefusal | undefined {
  if (hubMessage !== undefined) {
    return { kind: 'hub', message: hubMessage };
  }
  if (!user || !user.name) {
    return undefined;
  }
  const naming = menus.filter((m) => m.permission && (m.relatedRoute || []).some((r) => !!path.match(r)));
  if (naming.length === 0 || naming.some((m) => checkPermission(m.permission, '?', user))) {
    return undefined;
  }
  return { kind: 'page', label: naming[0].label };
}
