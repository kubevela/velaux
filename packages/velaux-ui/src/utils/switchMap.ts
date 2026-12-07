// A map of on/off switches: kro's featureGates and any {[string]: bool}.
// `+ui:type=SwitchMap` draws a struct of named bools this way, and a map
// whose values are bools is drawn so without a hint.

import type { UIParam } from '@velaux/data';

export interface SwitchRow {
  key: string;
  label: string;
  description?: string;
  on: boolean;
  // named rows are those the definition lists; the others were added by name
  // and can be removed.
  named: boolean;
}

export function isSwitchMap(param: UIParam): boolean {
  return param.uiType === 'SwitchMap' || (param.uiType === 'KV' && param.additionalParameter?.uiType === 'Switch');
}

// switchRows are the named switches in the definition's order, each at its
// value or else its default, then the other names set, alphabetically.
export function switchRows(named: UIParam[] | undefined, value: Record<string, any> | undefined): SwitchRow[] {
  const v = value || {};
  const rows: SwitchRow[] = (named || []).map((p) => ({
    key: p.jsonKey,
    label: p.label || p.jsonKey,
    description: p.description,
    on: v[p.jsonKey] === undefined ? p.validate?.defaultValue === true : v[p.jsonKey] === true,
    named: true,
  }));
  const listed = new Set(rows.map((r) => r.key));
  Object.keys(v)
    .filter((k) => !listed.has(k))
    .sort()
    .forEach((k) => rows.push({ key: k, label: k, on: v[k] === true, named: false }));
  return rows;
}

export function withSwitch(value: Record<string, any> | undefined, key: string, on: boolean): Record<string, any> {
  return { ...(value || {}), [key]: on };
}

export function withoutSwitch(value: Record<string, any> | undefined, key: string): Record<string, any> | undefined {
  const out = { ...(value || {}) };
  delete out[key];
  return Object.keys(out).length ? out : undefined;
}

// canAddSwitch reports whether a name can be added: one word, not already a
// row.
export function canAddSwitch(name: string, rows: SwitchRow[]): boolean {
  return /^[A-Za-z0-9_.\/-]+$/.test(name) && !rows.some((r) => r.key === name);
}
