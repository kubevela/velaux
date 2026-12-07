import { expect } from 'chai';

import { addKVRow, kvList, kvRows } from '../kvList';

describe('kvList', () => {
  it('opens one row per map, in order, and gives them back', () => {
    const value = [{ cluster: 'dev', url: 'https://dev' }, { cluster: 'prod' }];
    const rows = kvRows(value);
    expect(rows.map((r) => r.value)).to.deep.equal(value);
    expect(new Set(rows.map((r) => r.id)).size).to.equal(2);
    expect(kvList(rows)).to.deep.equal(value);
  });

  it('opens an item that is not a map as an empty row', () => {
    expect(kvRows(['x', null, [1], 3]).map((r) => r.value)).to.deep.equal([{}, {}, {}, {}]);
  });

  it('opens nothing for an unset or non-list value', () => {
    expect(kvRows(undefined)).to.deep.equal([]);
    expect(kvRows({ a: 'b' })).to.deep.equal([]);
  });

  it('adds an empty row at the end', () => {
    const rows = addKVRow(kvRows([{ a: 'b' }]));
    expect(kvList(rows)).to.deep.equal([{ a: 'b' }, {}]);
  });

  it('unsets the field when the last row is removed', () => {
    expect(kvList([])).to.equal(undefined);
  });
});
