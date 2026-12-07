// i18nSeparators makes every key a plain string: keys are the English text, which may contain ':' and '.'.
export const i18nSeparators = { keySeparator: false, nsSeparator: false } as const;

/**
 * asWritten translates text a definition supplies, such as a parameter's help:
 * a translation where one exists, otherwise the text as written. Interpolation
 * is skipped, so a `{{.x}}` template in the text is shown rather than read as a
 * missing variable; post-processors such as the terminology still apply.
 */
export function asWritten(i18n: { t: (key: string, options?: any) => any }, text: string): string {
  return String(i18n.t(text, { skipInterpolation: true }));
}
