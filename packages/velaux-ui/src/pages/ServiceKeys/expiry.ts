// expiryChoices are lives a key may be given, in hours, up to the longest this
// VelaUX allows, which is always offered; a portal replaces its keys before
// they end.
export const expiryChoices = (maxHours: number) => {
  const label = (h: number) => (h % 24 === 0 ? `${h / 24} days` : `${h} hours`);
  const choices = [7 * 24, 30 * 24, 90 * 24].filter((h) => h < maxHours);
  return [...choices, maxHours].map((h) => ({ label: label(h), value: h }));
};
