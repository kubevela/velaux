import * as yaml from 'js-yaml';

export type YAMLMap = Record<string, any>;

/**
 * YAMLMapParse is what the text of a YAML editor holds: a map, nothing (the
 * field is unset), or an error saying why the text is neither.
 */
export type YAMLMapParse = { value?: YAMLMap; error?: string };

/**
 * parseYAMLMap reads the text of a YAML editor whose field holds an object.
 * Empty text, or text with only comments, unsets the field. The core schema
 * keeps dates and the like as the strings they were written as, since the value
 * is sent on as JSON.
 */
export function parseYAMLMap(text: string): YAMLMapParse {
  let loaded: unknown;
  try {
    loaded = yaml.load(text, { schema: yaml.CORE_SCHEMA });
  } catch (err: any) {
    return { error: yamlError(err) };
  }
  if (loaded === undefined || loaded === null) {
    return {};
  }
  if (Array.isArray(loaded)) {
    return { error: 'Enter a map of keys and values, not a list.' };
  }
  if (typeof loaded !== 'object') {
    return { error: `Enter a map of keys and values, not a single ${typeof loaded}.` };
  }
  return { value: loaded as YAMLMap };
}

// yamlError is a parse error on one line, without the snippet js-yaml draws
// under its message.
function yamlError(err: any): string {
  const mark = err?.mark;
  if (err?.reason && mark && typeof mark.line === 'number') {
    return `${err.reason} (line ${mark.line + 1}, column ${mark.column + 1})`;
  }
  return err?.message || String(err);
}

/**
 * dumpYAMLMap is the editor text for a field's value: empty when it is unset.
 */
export function dumpYAMLMap(value?: YAMLMap | null): string {
  if (value === undefined || value === null) {
    return '';
  }
  return yaml.dump(value, { schema: yaml.CORE_SCHEMA, lineWidth: -1 });
}
