// SEARCH_THRESHOLD is how many choices a generated form's select shows before
// it takes typing to narrow them; a shorter list stays a plain select.
export const SEARCH_THRESHOLD = 8;

// searchable says whether a select with these choices takes a search.
export function searchable(choices: unknown[]): boolean {
  return choices.length > SEARCH_THRESHOLD;
}

// matchesChoice keeps a choice whose label, as shown, or whose value, as
// written, holds what was typed, case ignored.
export function matchesChoice(typed: string, choice: { label?: unknown; value?: unknown }): boolean {
  const key = String(typed ?? '')
    .trim()
    .toLowerCase();
  if (!key) {
    return true;
  }
  return [choice.label, choice.value].some(
    (v) => v !== undefined && v !== null && String(v).toLowerCase().includes(key)
  );
}
