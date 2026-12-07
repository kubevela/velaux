// A Kubernetes quantity, CPU or memory, as an amount and a unit: the CPU and
// Memory widgets of `+ui:type=CPU` and `+ui:type=Memory`. The value is always
// written as a string, which a `string | number` CPU parameter takes too.

export type QuantityKind = 'cpu' | 'memory';

export const quantityUnits: Record<QuantityKind, Array<{ label: string; value: string }>> = {
  cpu: [
    { label: 'millicores', value: 'm' },
    { label: 'cores', value: '' },
  ],
  memory: [
    { label: 'Mi', value: 'Mi' },
    { label: 'Gi', value: 'Gi' },
    { label: 'Ki', value: 'Ki' },
    { label: 'Ti', value: 'Ti' },
    { label: 'M', value: 'M' },
    { label: 'G', value: 'G' },
    { label: 'k', value: 'k' },
    { label: 'T', value: 'T' },
    { label: 'bytes', value: '' },
  ],
};

const patterns: Record<QuantityKind, RegExp> = {
  cpu: /^([0-9]+(?:\.[0-9]+)?)(m?)$/,
  memory: /^([0-9]+(?:\.[0-9]+)?)(Ki|Mi|Gi|Ti|Pi|Ei|k|M|G|T|P|E)?$/,
};

const examples: Record<QuantityKind, string> = { cpu: '500m or 0.5', memory: '512Mi or 1Gi' };

// splitQuantity reads a stored value. Text it cannot read stays as the
// amount, beside the usual unit, so the field shows what needs correcting.
export function splitQuantity(value: unknown, kind: QuantityKind): { amount: string; unit: string } {
  const usual = quantityUnits[kind][0].value;
  if (value === undefined || value === null || value === '') {
    return { amount: '', unit: usual };
  }
  const text = String(value);
  const m = patterns[kind].exec(text);
  if (!m) {
    return { amount: text, unit: usual };
  }
  return { amount: m[1], unit: m[2] || '' };
}

// joinQuantity is the value an amount and a unit write; none while the amount
// is empty.
export function joinQuantity(amount: string, unit: string): string | undefined {
  const a = amount.trim();
  return a === '' ? undefined : a + unit;
}

// checkQuantity is what is wrong with a value, if anything.
export function checkQuantity(value: unknown, kind: QuantityKind): string | undefined {
  if (value === undefined || value === null || value === '') {
    return undefined;
  }
  const m = patterns[kind].exec(String(value));
  if (!m) {
    return `Enter a number, such as ${examples[kind]}.`;
  }
  const whole = !m[1].includes('.');
  if (kind === 'cpu' && m[2] === 'm' && !whole) {
    return 'Millicores are a whole number, such as 500m.';
  }
  if (kind === 'memory' && !m[2] && !whole) {
    return 'Bytes are a whole number; use a unit such as Mi for less.';
  }
  return undefined;
}
