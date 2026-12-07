import { expect } from 'chai';

import { gibibytes } from '../../pages/AllHubsClusters/units';

describe('gibibytes', () => {
  it('shows bytes as GiB to one decimal place', () => {
    expect(gibibytes(16 * 2 ** 30)).to.equal(16);
    expect(gibibytes(8190 * 2 ** 20)).to.equal(8);
    expect(gibibytes(1.25 * 2 ** 30)).to.equal(1.3);
  });
});
