// labelledOptions shows each choice by the label its +ui:optionLabel hint
// names, matched on the value as written, and by its value otherwise.
export function labelledOptions<T extends { label: string; value: unknown }>(
  param: { style?: { optionLabels?: Record<string, string> } },
  options: T[]
): T[] {
  const labels = param.style?.optionLabels;
  if (!labels) {
    return options;
  }
  return options.map((option) => {
    const label = labels[String(option.value)];
    return label ? { ...option, label } : option;
  });
}
