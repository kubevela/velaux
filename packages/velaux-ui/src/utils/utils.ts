import _ from 'lodash';
import { pickerOption } from './requiresAddon';
import type { PickerOption } from './requiresAddon';
import { isUsable } from './restrictions';

import type { ComponentDefinitionsBase, Endpoint } from '@velaux/data';

type SelectGroupType = Array<{
  label: string;
  children: PickerOption[];
}>;

// PickerAddons are the enabled addons, and how a picker says one is needed.
export type PickerAddons = { enabled?: string[]; reason: (addon: string) => string };

// code from https://github.com/kubernetes-client/javascript/blob/master/src/util.ts#L17
export function findSuffix(quantity: string): string {
  let ix = quantity.length - 1;
  while (ix >= 0 && !/[\.0-9]/.test(quantity.charAt(ix))) {
    ix--;
  }
  return ix === -1 ? '' : quantity.substring(ix + 1);
}

// code from https://github.com/kubernetes-client/javascript/blob/master/src/util.ts#L17
export function quantityToScalar(quantity: string): number | bigint {
  if (!quantity) {
    return 0;
  }
  const suffix = findSuffix(quantity);
  if (suffix === '') {
    const num = Number(quantity).valueOf();
    if (isNaN(num)) {
      throw new Error('Unknown quantity ' + quantity);
    }
    return num;
  }
  switch (suffix) {
    case 'n':
      return Number(quantity.substr(0, quantity.length - 1)).valueOf() / 1_000_000_000.0;
    case 'u':
      return Number(quantity.substr(0, quantity.length - 1)).valueOf() / 1_000_000.0;
    case 'm':
      return Number(quantity.substr(0, quantity.length - 1)).valueOf() / 1000.0;
    case 'k':
      return BigInt(quantity.substr(0, quantity.length - 1)) * BigInt(1000);
    case 'M':
      return BigInt(quantity.substr(0, quantity.length - 1)) * BigInt(1000 * 1000);
    case 'G':
      return BigInt(quantity.substr(0, quantity.length - 1)) * BigInt(1000 * 1000 * 1000);
    case 'T':
      return BigInt(quantity.substr(0, quantity.length - 1)) * BigInt(1000 * 1000 * 1000) * BigInt(1000);
    case 'P':
      return BigInt(quantity.substr(0, quantity.length - 1)) * BigInt(1000 * 1000 * 1000) * BigInt(1000 * 1000);
    case 'E':
      return BigInt(quantity.substr(0, quantity.length - 1)) * BigInt(1000 * 1000 * 1000) * BigInt(1000 * 1000 * 1000);
    case 'Ki':
      return BigInt(quantity.substr(0, quantity.length - 2)) * BigInt(1024);
    case 'Mi':
      return BigInt(quantity.substr(0, quantity.length - 2)) * BigInt(1024 * 1024);
    case 'Gi':
      return BigInt(quantity.substr(0, quantity.length - 2)) * BigInt(1024 * 1024 * 1024);
    case 'Ti':
      return BigInt(quantity.substr(0, quantity.length - 2)) * BigInt(1024 * 1024 * 1024) * BigInt(1024);
    case 'Pi':
      return BigInt(quantity.substr(0, quantity.length - 2)) * BigInt(1024 * 1024 * 1024) * BigInt(1024 * 1024);
    case 'Ei':
      return BigInt(quantity.substr(0, quantity.length - 2)) * BigInt(1024 * 1024 * 1024) * BigInt(1024 * 1024 * 1024);
    default:
      throw new Error(`Unknown suffix: ${suffix}`);
  }
}

// definitionOption is a definition as a picker offers it, by type, with the
// current line of a crate's definition installed in several lines marked, and
// one whose addon is not enabled offered disabled.
export function definitionOption(
  item: { name: string; type?: string; currentLine?: boolean; requiresAddon?: string },
  current = 'current',
  addons?: PickerAddons
) {
  return pickerOption(item, addons?.enabled, addons?.reason || ((a) => a), current);
}

// transComponentDefinitions groups component types for a picker, leaving out
// those the application's namespaces may not use, and any group left empty.
export function transComponentDefinitions(
  componentDefinitions: ComponentDefinitionsBase[],
  current?: string,
  addons?: PickerAddons
) {
  const defaultCoreDataSource = ['k8s-objects', 'task', 'webservice', 'worker'];
  const cloud: SelectGroupType = [
    {
      label: 'Cloud',
      children: [],
    },
  ];
  const core: SelectGroupType = [
    {
      label: 'Core',
      children: [],
    },
  ];
  const custom: SelectGroupType = [
    {
      label: 'Custom',
      children: [],
    },
  ];
  (componentDefinitions || []).filter(isUsable).map((item) => {
    const option = definitionOption(item, current, addons);
    if (item.workloadType === 'configurations.terraform.core.oam.dev') {
      cloud[0].children.push(option);
    } else if (defaultCoreDataSource.includes(item.name)) {
      core[0].children.push(option);
    } else {
      custom[0].children.push(option);
    }
  });
  return [...core, ...custom, ...cloud].filter((group) => group.children.length > 0);
}

export function getLink(endpointObj: Endpoint) {
  const { appProtocol, host } = endpointObj.endpoint;
  let { port, protocol = '', path = '' } = endpointObj.endpoint;
  protocol = protocol.toLocaleLowerCase();
  if (appProtocol && appProtocol !== '') {
    protocol = appProtocol;
  }
  // Support to open this address in a new window directly.
  if (protocol == 'tcp') {
    protocol = 'http';
  }
  if (host == '') {
    return path;
  }
  if (path === '/') {
    path = '';
  }
  if ((protocol === 'https' && port == 443) || (protocol === 'http' && port === 80)) {
    port = '';
  } else {
    port = ':' + port;
  }
  return protocol + '://' + host + port + path;
}

export function getValue(key: string, value: any): any {
  if (!value) {
    return null;
  }
  if (key.indexOf('.') > -1) {
    const currentKey: string = key.substring(0, key.indexOf('.'));
    const nextKey: string = key.substring(key.indexOf('.') + 1);
    return getValue(nextKey, value[currentKey]);
  }
  if (!value) {
    return null;
  }
  return value[key];
}

export function getSelectLabel(data: Array<{ name: string; alias?: string }>): Array<{ label: string; value: string }> {
  return (data || []).map((item: { name: string; alias?: string }) => {
    return { label: item.alias || item.name, value: item.name };
  });
}

export function getMatchParamObj(match: { params: any }, name: string) {
  return match.params && match.params[name];
}

/**
 * Get browser name agent version
 * return browser name version
 * */
export function getBrowserNameAndVersion() {
  const agent = navigator.userAgent.toLowerCase();
  const regStr_ie = /msie [\d.]+/gi;
  const regStr_ff = /firefox\/[\d.]+/gi;
  const regStr_chrome = /chrome\/[\d.]+/gi;
  const regStr_saf = /safari\/[\d.]+/gi;
  let browserNV: any;
  //IE
  if (agent.indexOf('msie') > 0) {
    browserNV = agent.match(regStr_ie);
  }
  //firefox
  if (agent.indexOf('firefox') > 0) {
    browserNV = agent.match(regStr_ff);
  }
  //Chrome
  if (agent.indexOf('chrome') > 0) {
    browserNV = agent.match(regStr_chrome);
  }
  //Safari
  if (agent.indexOf('safari') > 0 && agent.indexOf('chrome') < 0) {
    browserNV = agent.match(regStr_saf);
  }
  browserNV = browserNV.toString();
  //other
  if ('' == browserNV) {
    browserNV = 'Is not a standard browser';
  }
  //Here does not display "/"
  if (browserNV.indexOf('firefox') != -1 || browserNV.indexOf('chrome') != -1) {
    browserNV = browserNV.replace('/', '');
  }
  //Here does not display space
  if (browserNV.indexOf('msie') != -1) {
    //msie replace IE & trim space
    browserNV = browserNV.replace('msie', 'ie').replace(/\s/g, '');
  }
  //return eg:ie9.0 firefox34.0 chrome37.0
  return browserNV;
}

export function downloadStringFile(content: string, filename: string) {
  const element = document.createElement('a');
  const file = new Blob([content], { type: 'text/plain' });
  element.href = URL.createObjectURL(file);
  element.download = filename;
  document.body.appendChild(element);
  element.click();
}
