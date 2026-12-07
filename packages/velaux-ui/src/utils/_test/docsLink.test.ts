import { expect } from 'chai';

import { docsLink } from '../docsLink';

describe('docs link', () => {
  it('keeps an http or https page', () => {
    expect(docsLink('https://docs.kargo.io/')).to.equal('https://docs.kargo.io/');
    expect(docsLink('http://example.com/a')).to.equal('http://example.com/a');
  });

  it('drops anything else', () => {
    expect(docsLink(undefined)).to.equal(undefined);
    expect(docsLink('')).to.equal(undefined);
    expect(docsLink('javascript:alert(1)')).to.equal(undefined);
    expect(docsLink(' https://x')).to.equal(undefined);
    expect(docsLink('/relative')).to.equal(undefined);
  });
});
