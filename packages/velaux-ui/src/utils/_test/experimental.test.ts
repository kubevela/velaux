import { expect } from 'chai';

import { isExperimentalOn, offeredExperimental, setExperimentalFeatures, whenExperimentalKnown } from '../experimental';

describe('experimental features', () => {
  it('are off until the server says they are on', () => {
    setExperimentalFeatures(undefined);
    expect(isExperimentalOn('releases')).to.equal(false);
    setExperimentalFeatures(['releases']);
    expect(isExperimentalOn('releases')).to.equal(true);
    expect(isExperimentalOn('other')).to.equal(false);
    setExperimentalFeatures([]);
    expect(isExperimentalOn('releases')).to.equal(false);
  });

  it('are known once the server has said', async () => {
    setExperimentalFeatures(['releases']);
    await whenExperimentalKnown();
    expect(isExperimentalOn('releases')).to.equal(true);
  });

  it('are offered only when VelaUX was started with their feature gate', () => {
    expect(offeredExperimental(undefined)).to.deep.equal([]);
    expect(offeredExperimental([])).to.deep.equal([]);
    expect(offeredExperimental(['releases']).map((f) => f.name)).to.deep.equal(['releases']);
    expect(offeredExperimental(['teleport'])).to.deep.equal([]);
  });
});
