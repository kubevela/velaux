import 'mocha';
import { assert } from 'chai';

import { wantsCustomError } from '../customError';

describe('wantsCustomError', () => {
  it('is false for a call made without options', () => {
    assert.isFalse(wantsCustomError(undefined));
    assert.isFalse(wantsCustomError(null));
    assert.isFalse(wantsCustomError({}));
  });

  it('is what the options or the caller ask for', () => {
    assert.isTrue(wantsCustomError({ customError: true }));
    assert.isTrue(wantsCustomError(undefined, true));
    assert.isFalse(wantsCustomError({ customError: false }, false));
  });
});
