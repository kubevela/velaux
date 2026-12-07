import { expect } from 'chai';

import { expiryChoices } from '../../pages/ServiceKeys/expiry';

describe('expiryChoices', () => {
  it('offers the usual lives up to the longest allowed', () => {
    expect(expiryChoices(90 * 24).map((c) => c.label)).to.deep.equal(['7 days', '30 days', '90 days']);
  });
  it('offers none past a shorter longest life, and always that life', () => {
    expect(expiryChoices(14 * 24).map((c) => c.value)).to.deep.equal([7 * 24, 14 * 24]);
    expect(expiryChoices(36).map((c) => c.label)).to.deep.equal(['36 hours']);
  });
});
