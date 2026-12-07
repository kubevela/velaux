import type { DefinitionBase } from '@velaux/data';

// matchesDefinition says whether a definition matches what was typed to find
// it: each word must appear in its name, type, alias or description.
export function matchesDefinition(def: DefinitionBase, query: string): boolean {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    return true;
  }
  const text = [def.name, def.type, def.alias, def.description].filter(Boolean).join(' ').toLowerCase();
  return words.every((w) => text.includes(w));
}
