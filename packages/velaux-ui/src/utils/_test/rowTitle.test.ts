import { expect } from 'chai';

import { rowTitle } from '../rowTitle';

describe('list row title', () => {
  it('names a row by its key field where it has one', () => {
    expect(rowTitle(0, 'worker')).to.equal('worker');
    expect(rowTitle(3, 42)).to.equal('42');
  });

  it('numbers a row with nothing to name it, from one', () => {
    expect(rowTitle(0, undefined)).to.equal('#1');
    expect(rowTitle(2, '')).to.equal('#3');
    expect(rowTitle(1, { kind: 'Image' })).to.equal('#2');
  });
});
