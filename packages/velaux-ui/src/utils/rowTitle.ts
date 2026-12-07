// rowTitle is what a list row is called beside the list's label: the row's
// key field where it holds a plain value, otherwise its place in the list,
// counted from one.
export function rowTitle(index: number, name: unknown): string {
  if ((typeof name === 'string' && name !== '') || typeof name === 'number') {
    return String(name);
  }
  return `#${index + 1}`;
}
