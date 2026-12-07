// A parameter's conditions say when the form shows it: those written under a
// CUE if, and those of a +ui:showWhen hint, which arrive in the same shape.

import type { ParamCondition, UIParam } from '@velaux/data';

// conditionsHold reports whether a parameter is shown: every enable condition
// holds and no disable condition does. read gives the value a condition's
// jsonKey names.
export function conditionsHold(conditions: ParamCondition[] | undefined, read: (jsonKey: string) => any): boolean {
  if (!conditions || conditions.length == 0) {
    return true;
  }
  const action = { disable: 0, enable: 0 };
  let enableCount = 0;
  conditions.forEach((condition) => {
    const value = read(condition.jsonKey);
    if (condition.action == 'enable' || !condition.action) {
      enableCount += 1;
    }
    let match: boolean;
    switch (condition.op) {
      case 'in':
        match = Array.isArray(condition.value) && condition.value.includes(value);
        break;
      case '!=':
        match = condition.value != value;
        break;
      default:
        match = condition.value == value;
    }
    if (match) {
      action[condition.action || 'enable'] += 1;
    }
  });
  if (action.disable > 0) {
    return false;
  }
  return action.enable > 0 && action.enable == enableCount;
}

// withDefaults is a form's values with each unset field read as its default,
// so a condition on a field the form has not drawn (one under Advanced) sees
// the value it will take.
export function withDefaults(schema: UIParam[] | undefined, values: Record<string, any>): Record<string, any> {
  const out: Record<string, any> = { ...(values || {}) };
  (schema || []).forEach((p) => {
    if (out[p.jsonKey] === undefined && p.validate?.defaultValue !== undefined) {
      out[p.jsonKey] = p.validate.defaultValue;
    }
  });
  return out;
}

// visibleValues are the values a form submits: those of the fields it shows.
// A hidden field's value is left out, so the definition's default applies,
// and showing the field again brings the value back.
export function visibleValues(
  schema: UIParam[] | undefined,
  values: Record<string, any>,
  read: (jsonKey: string) => any
): Record<string, any> {
  const out: Record<string, any> = { ...(values || {}) };
  (schema || []).forEach((p) => {
    if (p.jsonKey in out && !conditionsHold(p.conditions, read)) {
      delete out[p.jsonKey];
    }
  });
  return out;
}
