import { expect } from 'chai';

import { harbourSign } from '../harbourSign';

describe('harbourSign', () => {
  it('fits a short display name on one line', () => {
    expect(harbourSign('EU West')).to.deep.equal({ lines: ['EU West'], title: 'EU West' });
    expect(harbourSign('Frankfurt Prod EU1')).to.deep.equal({
      lines: ['Frankfurt Prod EU1'],
      title: 'Frankfurt Prod EU1',
    });
  });

  it('wraps a longer name onto a second line at a word boundary', () => {
    expect(harbourSign('Frankfurt Production West').lines).to.deep.equal(['Frankfurt', 'Production West']);
    expect(harbourSign('Asia Pacific Singapore North').lines).to.deep.equal(['Asia Pacific', 'Singapore North']);
  });

  it('breaks a word mid-way only when it is longer than a line', () => {
    expect(harbourSign('Hauptrechenzentrumfrankfurt').lines).to.deep.equal(['Hauptrechenzentrum', 'frankfurt']);
  });

  it('cuts the second line at its last whole word past two lines, and keeps the name whole for hover', () => {
    const name = 'Frankfurt Production West Primary Region';
    const sign = harbourSign(name);
    expect(sign.lines).to.deep.equal(['Frankfurt', 'Production West…']);
    expect(sign.lines.every((l) => l.length <= 18)).to.equal(true);
    expect(sign.title).to.equal(name);
  });

  it('cuts mid-word past two lines only when no whole word fits', () => {
    expect(harbourSign('Frankfurt Hauptrechenzentrumnord').lines).to.deep.equal(['Frankfurt', 'Hauptrechenzentru…']);
  });

  it('is blank while there is no name yet', () => {
    expect(harbourSign('')).to.deep.equal({ lines: [], title: '' });
    expect(harbourSign('   ')).to.deep.equal({ lines: [], title: '' });
  });
});
