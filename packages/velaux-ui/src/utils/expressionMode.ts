// showsExpression reports whether a form field draws the expression editor. Only an expressible
// field can: elsewhere a value holding $( is plain text and shows as such. An expressible field
// follows its ƒx toggle once used, stays an expression while one it opened with is edited, and
// otherwise opens as one when its value holds $(.
export function showsExpression(field: {
  expressible: boolean;
  chosen?: boolean;
  opened?: boolean;
  value: unknown;
}): boolean {
  if (!field.expressible) {
    return false;
  }
  if (field.chosen !== undefined) {
    return field.chosen;
  }
  if (field.opened) {
    return true;
  }
  return typeof field.value === 'string' && field.value.indexOf('$(') > -1;
}
