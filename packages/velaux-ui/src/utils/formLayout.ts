// How a generated form lays out its fields: which share a row, which fold
// under Advanced, and which tab of the top-level form each one sits in.

import type { UIParam } from '@velaux/data';

import { needsInput } from './needsInput';
import { isSwitchMap } from './switchMap';

// shortTypes are the widgets narrow enough to share a row with others.
const shortTypes = [
  'Input',
  'Number',
  'Select',
  'Switch',
  'Password',
  'Suggest',
  'CPU',
  'Memory',
  'CPUNumber',
  'MemoryNumber',
  'DiskNumber',
  'Duration',
  'Cron',
  'SecretSelect',
  'SecretKeySelect',
  'ClusterSelect',
  'ComponentSelect',
  'PolicySelect',
];

// isShort reports whether a param shares its row: a narrow widget, or any
// widget whose +ui:colSpan asks for less than the whole row. A colSpan of 24
// keeps a narrow widget on a row of its own.
export function isShort(param: UIParam): boolean {
  const span = param.style?.colSpan;
  if (span) {
    return span < 24;
  }
  if (isSwitchMap(param)) {
    return false;
  }
  return shortTypes.includes(param.uiType) || !!param.style?.optionsFrom;
}

// hidesAsAdvanced reports whether a param folds away with Advanced off. Only a
// param marked +ui:advanced does: a form shows every other field, however many.
export function hidesAsAdvanced(param: UIParam, advancedOn: boolean): boolean {
  return !!param.style?.advanced && !advancedOn;
}

// General is the first tab, holding every top-level field without one of its own.
export const General = 'General';

const listTypes = ['Structs', 'StructMap'];

// tabOf names the tab a top-level param sits in:
//
//  1. its +ui:section, if it has one;
//  2. General, if it is +ui:advanced or shown only under a condition, so a
//     choice in the form never adds or removes a tab;
//  3. its own, named by its label, if it is a list of objects (Structs,
//     StructMap), or a group holding more than short fields (a list, a map,
//     YAML or a group of its own);
//  4. General otherwise.
export function tabOf(param: UIParam): string {
  if (param.style?.section) {
    return param.style.section;
  }
  if (param.style?.advanced || (param.conditions && param.conditions.length > 0)) {
    return General;
  }
  const label = param.label || param.jsonKey;
  if (listTypes.includes(param.uiType) && (param.subParameters || []).length > 0) {
    return label;
  }
  if (param.uiType === 'Group' && !isSwitchMap(param)) {
    if ((param.subParameters || []).some((p) => !p.disable && !isShort(p))) {
      return label;
    }
  }
  return General;
}

export type FormTab = {
  name: string;
  // required says the tab holds a field that must be filled in.
  required: boolean;
};

// formTabs lists the tabs of a form's shown top-level params: General first,
// then the others in the order their first param comes. A form with fewer
// than two tabs has none.
export function formTabs(shown: UIParam[]): FormTab[] {
  const tabs: FormTab[] = [];
  shown.forEach((p) => {
    const name = tabOf(p);
    let tab = tabs.find((t) => t.name === name);
    if (!tab) {
      tab = { name, required: false };
      tabs.push(tab);
    }
    if (needsInput(p)) {
      tab.required = true;
    }
  });
  const general = tabs.filter((t) => t.name === General);
  const ordered = [...general, ...tabs.filter((t) => t.name !== General)];
  return ordered.length < 2 ? [] : ordered;
}

// errorTabs names, in tab order, the tabs holding a param with an error.
export function errorTabs(tabs: FormTab[], shown: UIParam[], errorKeys: string[]): string[] {
  const named = new Set(shown.filter((p) => errorKeys.includes(p.jsonKey)).map(tabOf));
  return tabs.map((t) => t.name).filter((n) => named.has(n));
}

// takesSeveral reports whether a param is a list, so its picker takes more than one choice.
export function takesSeveral(param: UIParam): boolean {
  return param.uiType === 'Strings';
}
