import { expect } from 'chai';

import { checkQuantity, joinQuantity, splitQuantity } from '../quantity';

describe('quantity', () => {
  it('splits cpu into an amount and a unit', () => {
    expect(splitQuantity('500m', 'cpu')).to.deep.equal({ amount: '500', unit: 'm' });
    expect(splitQuantity('0.5', 'cpu')).to.deep.equal({ amount: '0.5', unit: '' });
    expect(splitQuantity(2, 'cpu')).to.deep.equal({ amount: '2', unit: '' });
  });

  it('splits memory into an amount and a unit', () => {
    expect(splitQuantity('512Mi', 'memory')).to.deep.equal({ amount: '512', unit: 'Mi' });
    expect(splitQuantity('1.5Gi', 'memory')).to.deep.equal({ amount: '1.5', unit: 'Gi' });
    expect(splitQuantity('1G', 'memory')).to.deep.equal({ amount: '1', unit: 'G' });
    expect(splitQuantity('1048576', 'memory')).to.deep.equal({ amount: '1048576', unit: '' });
  });

  it('starts an empty field on the usual unit', () => {
    expect(splitQuantity(undefined, 'cpu')).to.deep.equal({ amount: '', unit: 'm' });
    expect(splitQuantity('', 'memory')).to.deep.equal({ amount: '', unit: 'Mi' });
  });

  it('keeps text it cannot read as the amount, to be corrected', () => {
    expect(splitQuantity('lots', 'memory')).to.deep.equal({ amount: 'lots', unit: 'Mi' });
  });

  it('joins an amount and a unit as a string', () => {
    expect(joinQuantity('500', 'm')).to.equal('500m');
    expect(joinQuantity('2', '')).to.equal('2');
    expect(joinQuantity(' 512 ', 'Mi')).to.equal('512Mi');
    expect(joinQuantity('', 'Mi')).to.equal(undefined);
  });

  it('accepts what Kubernetes takes', () => {
    ['500m', '0.5', '2', '100m'].forEach((v) => expect(checkQuantity(v, 'cpu'), v).to.equal(undefined));
    ['512Mi', '1.5Gi', '1G', '1048576', '64Ki'].forEach((v) =>
      expect(checkQuantity(v, 'memory'), v).to.equal(undefined)
    );
    expect(checkQuantity(undefined, 'cpu')).to.equal(undefined);
  });

  it('refuses the rest, saying why', () => {
    expect(checkQuantity('0.5m', 'cpu')).to.equal('Millicores are a whole number, such as 500m.');
    expect(checkQuantity('1.5', 'memory')).to.equal('Bytes are a whole number; use a unit such as Mi for less.');
    expect(checkQuantity('-1', 'cpu')).to.equal('Enter a number, such as 500m or 0.5.');
    expect(checkQuantity('1.', 'memory')).to.equal('Enter a number, such as 512Mi or 1Gi.');
    expect(checkQuantity('5Mb', 'memory')).to.equal('Enter a number, such as 512Mi or 1Gi.');
  });
});
