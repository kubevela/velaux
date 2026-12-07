import { expect } from 'chai';

import { formProperties } from '../formProperties';

describe('formProperties', () => {
  const schema = { properties: { replicas: { default: 1 }, labels: { type: 'object' }, port: { default: 80 } } };

  it('starts a new trait from its schema defaults', () => {
    expect(formProperties(schema)).to.deep.equal({ replicas: 1, port: 80 });
  });

  it('opens a stored trait with its own values, untouched', () => {
    const stored = { labels: { team: 'shop' }, port: 8080 };
    expect(formProperties(schema, stored)).to.deep.equal(stored);
  });

  it('opens a stored trait with no properties as empty, not as the defaults', () => {
    expect(formProperties(schema, {})).to.deep.equal({});
  });

  it('has nothing to fill without a schema', () => {
    expect(formProperties(undefined)).to.equal(undefined);
    expect(formProperties({}, { port: 8080 })).to.deep.equal({ port: 8080 });
  });
});
