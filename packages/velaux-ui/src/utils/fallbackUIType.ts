import type { UIParam } from '@velaux/data';

/**
 * fallbackUIType is the widget for a param whose uiType this VelaUX does not
 * know, such as one a newer controller generates: KV for an object without
 * fields of its own, Input for anything else, so the field is still drawn.
 * A uiSchema carries no schema type, so an object is told by what the param
 * says of itself: free-form keys (`additional`), or an object as its value or
 * default.
 */
export function fallbackUIType(param: UIParam, value?: any): 'KV' | 'Input' {
  if (param.subParameters && param.subParameters.length > 0) {
    return 'Input';
  }
  if (param.additional || param.additionalParameter) {
    return 'KV';
  }
  const shown = value !== undefined ? value : param.validate?.defaultValue;
  if (shown !== null && typeof shown === 'object' && !Array.isArray(shown)) {
    return 'KV';
  }
  return 'Input';
}
