/**
 * formProperties is what a definition's properties form opens with: a stored
 * trait or component's own properties, untouched, or for a new one its schema's
 * defaults.
 */
export function formProperties(
  schema: { properties?: Record<string, { default?: any }> } | undefined,
  stored?: Record<string, any>,
): Record<string, any> | undefined {
  if (stored !== undefined) {
    return stored;
  }
  if (!schema?.properties) {
    return undefined;
  }
  const defaults: Record<string, any> = {};
  for (const key in schema.properties) {
    if (schema.properties[key].default !== undefined) {
      defaults[key] = schema.properties[key].default;
    }
  }
  return defaults;
}
