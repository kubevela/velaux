import { expect } from 'chai';

import { addonDocsURL } from '../addonDocs';

describe('addon docs link', () => {
  it('points an addon from the catalog registries at its page on kubevela.io', () => {
    expect(addonDocsURL('fluxcd', 'KubeVela')).to.equal('https://kubevela.io/addons/catalog/fluxcd/');
    expect(addonDocsURL('kserve', 'experimental')).to.equal('https://kubevela.io/addons/catalog/kserve/');
  });

  it('gives no link for an addon from any other registry', () => {
    expect(addonDocsURL('fluxcd', 'my-registry')).to.equal(undefined);
    expect(addonDocsURL('fluxcd', undefined)).to.equal(undefined);
    expect(addonDocsURL('', 'KubeVela')).to.equal(undefined);
  });
});
