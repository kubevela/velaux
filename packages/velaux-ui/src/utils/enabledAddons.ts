import { getEnabledAddons } from '../api/addons';

// maxAge is how long the enabled addons are reused before they are read again,
// so the forms of one page share a read and still see an addon enabled since.
const maxAge = 15 * 1000;

let cached: { at: number; names: Promise<string[] | undefined> } | undefined;

// enabledAddonNames are the addons enabled on the hub, or undefined when they
// cannot be read, which holds nothing back.
export function enabledAddonNames(): Promise<string[] | undefined> {
  const now = Date.now();
  if (!cached || now - cached.at > maxAge) {
    cached = {
      at: now,
      names: getEnabledAddons({ customError: true })
        .then((res: { enabledAddons?: Array<{ name: string }> } | undefined) =>
          res ? (res.enabledAddons || []).map((a) => a.name) : undefined
        )
        .catch(() => undefined),
    };
  }
  return cached.names;
}

// forgetEnabledAddons drops the cached list, after an addon is enabled or
// disabled.
export function forgetEnabledAddons() {
  cached = undefined;
}
