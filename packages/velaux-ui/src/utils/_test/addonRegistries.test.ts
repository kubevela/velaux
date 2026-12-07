import { expect } from 'chai';

import type { AddonRegistry } from '@velaux/data';
import { experimentalRegistry, registryRow } from '../../pages/Addons/components/registry-manage/registries';

describe('addon registries', () => {
  it('adds the experimental catalog from where KubeVela publishes it', () => {
    expect(experimentalRegistry).to.deep.equal({
      name: 'experimental',
      helm: { url: 'https://kubevela.github.io/catalog/experimental' },
    });
  });
});

describe('registryRow', () => {
  it('reads a Gitee registry from its gitee source', () => {
    const row = registryRow({
      name: 'mirror',
      gitee: { url: 'https://gitee.com/kubevela/catalog', path: 'addons', token: '' },
    } as AddonRegistry);
    expect(row).to.deep.equal({
      name: 'mirror',
      type: 'Gitee',
      url: 'https://gitee.com/kubevela/catalog',
      path: 'addons',
      repo: '',
    });
  });

  it('reads each other kind of registry', () => {
    expect(registryRow({ name: 'KubeVela', helm: { url: 'https://h' } } as AddonRegistry)).to.include({
      type: 'Helm',
      url: 'https://h',
    });
    expect(registryRow({ name: 'g', git: { url: 'https://github.com/x', path: 'p' } } as AddonRegistry)).to.include({
      type: 'Github',
      url: 'https://github.com/x',
      path: 'p',
    });
    expect(registryRow({ name: 'l', gitlab: { url: 'https://gl', path: 'p', repo: 'r' } } as AddonRegistry)).to.include(
      { type: 'Gitlab', repo: 'r' }
    );
    expect(
      registryRow({ name: 'o', oss: { end_point: 'https://oss', bucket: 'b', path: 'p' } } as AddonRegistry)
    ).to.include({ type: 'OSS', url: 'https://oss', path: 'b/p' });
  });
});
