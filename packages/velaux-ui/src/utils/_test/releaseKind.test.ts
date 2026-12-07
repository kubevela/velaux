import { expect } from 'chai';

import { kindLabel } from '../../pages/Releases/kind';

describe('kindLabel', () => {
  it('names an addon or crate by its kind', () => {
    expect(kindLabel({ kind: 'crate', type: 'crate' })).to.equal('crate');
    expect(kindLabel({ kind: 'addon', type: 'addon' })).to.equal('addon');
  });
  it('names a definition by its type', () => {
    expect(kindLabel({ kind: 'definition', type: 'trait' })).to.equal('trait');
  });
});
