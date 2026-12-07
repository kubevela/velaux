// A parameter that is one of several structs, with `+ui:oneOf`, is drawn as a
// choice of sub-form: one option per branch (its subParameterGroupOption),
// and below it only the fields of the chosen branch.

import type { GroupOption, UIParam } from '@velaux/data';

// splitOptions puts the common options first, as buttons, and the rarer
// (advanced) ones behind "More".
export function splitOptions(options: GroupOption[]) {
  return { common: options.filter((o) => !o.advanced), more: options.filter((o) => o.advanced) };
}

// chosenOption is the option a value was written for: the one holding the
// most of its fields, and among those the first. A new value starts on the
// first common option.
export function chosenOption(options: GroupOption[], value?: Record<string, any>): GroupOption | undefined {
  const keys = Object.keys(value || {}).filter((k) => value?.[k] !== undefined);
  const ordered = [...splitOptions(options).common, ...splitOptions(options).more];
  let best: GroupOption | undefined = ordered[0];
  let bestScore = 0;
  ordered.forEach((o) => {
    const score = keys.filter((k) => o.keys.includes(k)).length - keys.filter((k) => !o.keys.includes(k)).length * 0.5;
    if (keys.length > 0 && score > bestScore) {
      best = o;
      bestScore = score;
    }
  });
  return best;
}

// keepForOption is a value as a newly chosen option takes it: the fields the
// option shares with the old one, and nothing of the branch left behind.
export function keepForOption(value: Record<string, any> | undefined, option: GroupOption): Record<string, any> {
  const out: Record<string, any> = {};
  Object.keys(value || {}).forEach((k) => {
    if (option.keys.includes(k)) {
      out[k] = value?.[k];
    }
  });
  return out;
}

// optionParams are the fields the chosen option shows, in its order. A field
// only this option has is what makes it this option, so it is required here,
// though the union of every branch lists it as optional.
export function optionParams(params: UIParam[] | undefined, option: GroupOption, options: GroupOption[]): UIParam[] {
  const own = (k: string) => !options.some((o) => o !== option && o.keys.includes(k));
  return option.keys
    .map((k) => (params || []).find((p) => p.jsonKey === k))
    .filter((p): p is UIParam => !!p)
    .map((p) => (own(p.jsonKey) ? { ...p, validate: { ...(p.validate || {}), required: true } } : p));
}
