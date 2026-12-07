import { expect } from 'chai';

import type { Config } from '@velaux/data';
import { needsDistribution } from '../../pages/Configs/components/CreateConfigDialog/distribution';

describe('needsDistribution', () => {
  const created = (legacy: boolean) => ({ name: 'c', legacy } as Config);

  it('asks for a legacy project config of a distributable template to be distributed', () => {
    expect(needsDistribution('image-registry', created(true), 'team-a')).to.equal(true);
    expect(needsDistribution('helm-repository', created(true), 'team-a')).to.equal(true);
    expect(needsDistribution('tls-certificate', created(true), 'team-a')).to.equal(true);
  });

  it('does not for a global config, which no project distributes', () => {
    expect(needsDistribution('image-registry', created(true), undefined)).to.equal(false);
    expect(needsDistribution('image-registry', created(true), '')).to.equal(false);
  });

  it('does not for a Config the controller renders', () => {
    expect(needsDistribution('image-registry', created(false), 'team-a')).to.equal(false);
  });

  it('does not for other templates', () => {
    expect(needsDistribution('cluster-info', created(true), 'team-a')).to.equal(false);
  });
});
