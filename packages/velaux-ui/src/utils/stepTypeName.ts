// stepTypeName is how a step picker names a step type: as an Application
// writes it, crate/line/name for a crate's definition, else its name.
export function stepTypeName(def: { name: string; type?: string }): string {
  return def.type || def.name;
}

// stepTypeInitials are the two letters a step type without an icon is drawn
// with, from its own name: past a crate and its line, so each of a crate's
// steps reads differently.
export function stepTypeInitials(type: string): string {
  const name = type.split('/').pop() || type;
  return name
    .split(/[-_0-9]/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0].toUpperCase())
    .join('');
}
