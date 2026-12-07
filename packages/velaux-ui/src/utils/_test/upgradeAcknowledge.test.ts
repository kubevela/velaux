import { expect } from 'chai';

import { allAccepted } from '../upgradeAcknowledge';

describe('upgradeAcknowledge', () => {
  const check = {
    from: '0.15.0',
    to: '0.16.0',
    boundaries: [
      { name: 'a', from: '0.15.0', to: '0.16.0', message: '' },
      { name: 'b', from: '0.15.0', to: '0.16.0', message: '' },
    ],
  };
  it('waits for every boundary to be accepted', () => {
    expect(allAccepted(check, [])).to.equal(false);
    expect(allAccepted(check, ['a'])).to.equal(false);
    expect(allAccepted(check, ['b', 'a'])).to.equal(true);
  });
  it('has nothing to accept without boundaries', () => {
    expect(allAccepted({ ...check, boundaries: [] }, [])).to.equal(false);
  });
});
