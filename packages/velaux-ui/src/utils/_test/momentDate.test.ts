import 'mocha';
import { assert } from 'chai';

import { momentDate } from '../common';

describe('momentDate', () => {
  it('shows nothing for no time, as Go writes it', () => {
    assert.equal(momentDate(undefined), '');
    assert.equal(momentDate('0001-01-01T00:00:00Z'), '', 'a user who has never signed in');
  });

  it('shows a time', () => {
    assert.match(momentDate('2026-11-26T12:00:00Z'), /^2026\/11\/26 \d\d:\d\d:\d\d$/);
  });
});
