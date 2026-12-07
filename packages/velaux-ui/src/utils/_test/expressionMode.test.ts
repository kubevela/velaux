import { expect } from 'chai';

import { showsExpression } from '../expressionMode';

describe('showsExpression', () => {
  it('opens a field holding $( as an expression where expressions are offered', () => {
    expect(showsExpression({ expressible: true, value: '$(source.env.tier)' })).to.equal(true);
    expect(showsExpression({ expressible: true, value: 'nginx' })).to.equal(false);
  });
  it('shows the plain field, value and all, where the field is not expressible', () => {
    expect(showsExpression({ expressible: false, value: '$(source.env.tier)' })).to.equal(false);
    expect(showsExpression({ expressible: false, value: 'x', opened: true })).to.equal(false);
    expect(showsExpression({ expressible: false, value: 'x', chosen: true })).to.equal(false);
  });
  it('follows the ƒx toggle, then the mode the field opened in', () => {
    expect(showsExpression({ expressible: true, value: '$(a)', chosen: false })).to.equal(false);
    expect(showsExpression({ expressible: true, value: 'plain', chosen: true })).to.equal(true);
    expect(showsExpression({ expressible: true, value: 'half-typed', opened: true })).to.equal(true);
  });
});
