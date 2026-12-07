// A parameter or definition that only works once another addon is enabled
// names it: `+ui:requiresAddon=<addon>` on a parameter, the
// custom.definition.oam.dev/ui-requires-addon annotation on a definition. The
// form shows it disabled, with the reason, until that addon is enabled.
// `+ui:requiresAddon=<choice>:<addon>` holds back one choice of a parameter
// the same way, leaving the field and its other choices alone.

import { isInstallWithField } from './installWith';

// missingAddon is the addon still needed: required, not enabled, and not one
// the form installs itself (an addon's own dependencies). While the enabled
// addons are unknown nothing is missing, so a failed read never locks a form.
export function missingAddon(required: string | undefined, enabled: string[] | undefined, provided: string[] = []) {
  if (!required || !enabled) {
    return undefined;
  }
  if (enabled.includes(required) || provided.includes(required)) {
    return undefined;
  }
  return required;
}

// paramMissingAddon is missingAddon for a form parameter. An installWith field
// chooses what installs the addon's chart, enabling the addon it names as a
// dependency, so it is never held back by the hint.
export function paramMissingAddon(
  param: { jsonKey: string; style?: { requiresAddon?: string } },
  enabled: string[] | undefined,
  provided: string[] = []
) {
  if (isInstallWithField(param.jsonKey)) {
    return undefined;
  }
  return missingAddon(param.style?.requiresAddon, enabled, provided);
}

interface ChoiceParam {
  jsonKey: string;
  style?: { optionsRequireAddon?: Record<string, string> };
}

// choiceMissingAddon is the addon a chosen value still needs. A choice is
// matched as text, so `true` on a switch and numbers match too.
export function choiceMissingAddon(
  param: ChoiceParam,
  value: unknown,
  enabled: string[] | undefined,
  provided: string[] = []
) {
  if (value === undefined || value === null || isInstallWithField(param.jsonKey)) {
    return undefined;
  }
  return missingAddon(param.style?.optionsRequireAddon?.[String(value)], enabled, provided);
}

// choiceOptions are a parameter's choices as the form offers them: a choice
// whose addon is not enabled is disabled, saying why.
export function choiceOptions<T extends { label: string; value: unknown }>(
  param: ChoiceParam,
  options: T[],
  enabled: string[] | undefined,
  provided: string[],
  reason: (addon: string) => string
): Array<T & { disabled?: boolean }> {
  return options.map((option) => {
    const addon = choiceMissingAddon(param, option.value, enabled, provided);
    return addon ? { ...option, label: `${option.label} (${reason(addon)})`, disabled: true } : option;
  });
}

export interface PickerOption {
  label: string;
  value: string;
  disabled?: boolean;
}

// pickerOption is a definition as a picker offers it, by type, with the current
// line of a crate's definition marked: disabled, and saying why, while the
// addon it requires is not enabled.
export function pickerOption(
  item: { name: string; type?: string; currentLine?: boolean; requiresAddon?: string },
  enabled: string[] | undefined,
  reason: (addon: string) => string,
  current = 'current'
): PickerOption {
  const type = item.type || item.name;
  const label = item.currentLine ? `${type} (${current})` : type;
  const addon = missingAddon(item.requiresAddon, enabled);
  if (!addon) {
    return { label, value: type };
  }
  return { label: `${label} (${reason(addon)})`, value: type, disabled: true };
}
