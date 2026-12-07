import { expect } from 'chai';

import { matchesDefinition } from '../definitionSearch';

const notify = {
  name: 'notification',
  type: 'notification',
  alias: 'Notify',
  description: 'Send a message to Slack',
  status: 'enable',
};
const crate = {
  name: 'crossplane-v2alpha1-xrd',
  type: 'crossplane/v2alpha1/xrd',
  description: 'A composite resource',
  status: 'enable',
};

describe('definition search', () => {
  it('matches everything for an empty query', () => {
    expect(matchesDefinition(notify, '')).to.equal(true);
    expect(matchesDefinition(notify, '   ')).to.equal(true);
  });

  it('matches the name, type, alias or description, ignoring case', () => {
    expect(matchesDefinition(notify, 'NOTIF')).to.equal(true);
    expect(matchesDefinition(notify, 'notify')).to.equal(true);
    expect(matchesDefinition(notify, 'slack')).to.equal(true);
    expect(matchesDefinition(crate, 'crossplane/v2')).to.equal(true);
  });

  it('needs every word to match somewhere', () => {
    expect(matchesDefinition(crate, 'crossplane composite')).to.equal(true);
    expect(matchesDefinition(crate, 'crossplane slack')).to.equal(false);
  });
});
