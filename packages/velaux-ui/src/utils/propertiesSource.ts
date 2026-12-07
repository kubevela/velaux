import type { PropertiesFrom } from '@velaux/data';

// PropertiesMode is how a config's properties are given: the template's form,
// its code, or a Secret key holding them.
export type PropertiesMode = 'native' | 'code' | 'secret';

const propertiesKey = 'properties';

// propertiesModes are the ways a config of the template may be given its
// properties. Only a ConfigTemplate's configs can read a Secret, and a
// sensitive template's only from one, since VelaUX may not write them inline.
export function propertiesModes(template?: { legacy?: boolean; sensitive?: boolean }): PropertiesMode[] {
  if (!template || template.legacy) {
    return ['native', 'code'];
  }
  if (template.sensitive) {
    return ['secret'];
  }
  return ['native', 'code', 'secret'];
}

// defaultSecretKey is the key offered first: properties, the one a config reads
// when it names none, else the Secret's first.
export function defaultSecretKey(keys: string[]): string {
  return keys.includes(propertiesKey) || keys.length === 0 ? propertiesKey : keys[0];
}

// propertiesRequest is the part of a config request that carries its properties.
export function propertiesRequest(
  mode: PropertiesMode,
  properties: any,
  secretRef?: { name: string; key?: string }
): { properties?: string; propertiesFrom?: PropertiesFrom } {
  if (mode === 'secret' && secretRef) {
    return { propertiesFrom: { secretRef } };
  }
  return { properties: JSON.stringify(properties) };
}
