import { expect } from 'chai';
import type { UIParam } from '@velaux/data';

import { fallbackUIType } from '../fallbackUIType';

const param = (extra: Partial<UIParam>): UIParam => ({
  jsonKey: 'values',
  label: 'Values',
  sort: 100,
  uiType: 'Future',
  ...extra,
});

describe('fallbackUIType', () => {
  it('draws a map with free-form keys as KV', () => {
    expect(fallbackUIType(param({ additional: true }))).to.equal('KV');
    expect(fallbackUIType(param({ additionalParameter: param({ jsonKey: '', uiType: 'Input' }) }))).to.equal('KV');
  });

  it('draws a field holding an object as KV', () => {
    expect(fallbackUIType(param({}), { replicaCount: 2 })).to.equal('KV');
    expect(fallbackUIType(param({ validate: { defaultValue: {} } }))).to.equal('KV');
  });

  it('reads the value before the default', () => {
    expect(fallbackUIType(param({ validate: { defaultValue: {} } }), 'text')).to.equal('Input');
  });

  it('draws an object with fields of its own as Input', () => {
    expect(fallbackUIType(param({ additional: true, subParameters: [param({ jsonKey: 'tag' })] }))).to.equal('Input');
  });

  it('draws anything else as Input', () => {
    expect(fallbackUIType(param({}))).to.equal('Input');
    expect(fallbackUIType(param({}), 'nginx')).to.equal('Input');
    expect(fallbackUIType(param({}), 3)).to.equal('Input');
    expect(fallbackUIType(param({}), ['a'])).to.equal('Input');
    expect(fallbackUIType(param({ validate: { defaultValue: null } }))).to.equal('Input');
  });
});
