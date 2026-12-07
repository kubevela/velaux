import { expect } from 'chai';

import { endpointQueryKey } from '../endpoints';

describe('endpointQueryKey', () => {
  const app: any = { name: 'shop', project: { name: 'retail' } };
  const env: any = { name: 'prod', appDeployName: 'shop', appDeployNamespace: 'prod-ns' };

  it('is undefined until the application and env binding have loaded', () => {
    expect(endpointQueryKey(undefined, undefined, 'prod')).to.equal(undefined);
    expect(endpointQueryKey(app, undefined, 'prod')).to.equal(undefined);
    expect(endpointQueryKey(undefined, env, 'prod')).to.equal(undefined);
    expect(endpointQueryKey({} as any, env, 'prod')).to.equal(undefined);
  });
  it('is set once both are known', () => {
    expect(endpointQueryKey(app, env, 'prod')).to.be.a('string');
  });
  it('changes with the environment', () => {
    const other: any = { name: 'staging', appDeployName: 'shop', appDeployNamespace: 'staging-ns' };
    expect(endpointQueryKey(app, env, 'prod')).to.not.equal(endpointQueryKey(app, other, 'staging'));
  });
});
