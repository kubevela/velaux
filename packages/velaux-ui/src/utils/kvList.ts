export type KVRow = { id: string; value: Record<string, any> };

let next = 0;
const rowID = () => `kv-row-${next++}`;

/**
 * kvRows are the rows a list of maps opens with, one per item. An item that is
 * not a map opens as an empty row.
 */
export function kvRows(value: unknown): KVRow[] {
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((item) => ({
    id: rowID(),
    value: item !== null && typeof item === 'object' && !Array.isArray(item) ? { ...item } : {},
  }));
}

/**
 * kvList is the list the rows hold, in order; no rows unsets the field.
 */
export function kvList(rows: KVRow[]): Record<string, any>[] | undefined {
  if (rows.length === 0) {
    return undefined;
  }
  return rows.map((row) => ({ ...row.value }));
}

/**
 * addKVRow appends an empty row.
 */
export function addKVRow(rows: KVRow[]): KVRow[] {
  return [...rows, { id: rowID(), value: {} }];
}
