import { expect } from 'chai';

import { defaultSecretKey, propertiesModes, propertiesRequest } from '../propertiesSource';

describe('where a config takes its properties', () => {
  it('offers a form, code or a Secret for a ConfigTemplate', () => {
    expect(propertiesModes({ legacy: false, sensitive: false })).to.deep.equal(['native', 'code', 'secret']);
  });

  it('offers only a Secret for a sensitive template, whose properties VelaUX may not write', () => {
    expect(propertiesModes({ legacy: false, sensitive: true })).to.deep.equal(['secret']);
  });

  it('offers no Secret for a legacy template, whose configs are Secrets VelaUX writes', () => {
    expect(propertiesModes({ legacy: true, sensitive: false })).to.deep.equal(['native', 'code']);
    expect(propertiesModes(undefined)).to.deep.equal(['native', 'code']);
  });

  it('picks the properties key when the Secret has one, else its first', () => {
    expect(defaultSecretKey(['config', 'properties'])).to.equal('properties');
    expect(defaultSecretKey(['config', 'token'])).to.equal('config');
    expect(defaultSecretKey([])).to.equal('properties');
  });

  it('sends the properties inline, or names the Secret in their place', () => {
    expect(propertiesRequest('native', { a: 1 })).to.deep.equal({ properties: '{"a":1}' });
    expect(propertiesRequest('code', { a: 1 })).to.deep.equal({ properties: '{"a":1}' });
    expect(propertiesRequest('secret', { a: 1 }, { name: 'hf', key: 'properties' })).to.deep.equal({
      propertiesFrom: { secretRef: { name: 'hf', key: 'properties' } },
    });
  });
});
