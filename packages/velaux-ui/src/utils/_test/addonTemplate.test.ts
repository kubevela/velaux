import { expect } from 'chai';

import { addonTemplate } from '../configSource';

describe('addonTemplate', () => {
  const shipped = [
    { name: 'kargo-admin', installed: false },
    { name: 'kargo-other', installed: true },
  ];
  it('is the named template the addon ships and the cluster lacks', () => {
    expect(addonTemplate('configs:kargo-admin', shipped)?.name).to.equal('kargo-admin');
    expect(addonTemplate('configs:x, kargo-admin;scope=shared', shipped)?.name).to.equal('kargo-admin');
  });
  it('is none once the cluster has it, so Configs are made as usual', () => {
    expect(addonTemplate('configs:kargo-other', shipped)).to.equal(undefined);
  });
  it('is none for a template the addon does not ship, or a source naming none', () => {
    expect(addonTemplate('configs:gitea-admin', shipped)).to.equal(undefined);
    expect(addonTemplate('configs:', shipped)).to.equal(undefined);
    expect(addonTemplate('clusters', shipped)).to.equal(undefined);
  });
});
