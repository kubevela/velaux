import { expect } from 'chai';

import { canAddSwitch, isSwitchMap, switchRows, withSwitch, withoutSwitch } from '../switchMap';

const known = [
  { jsonKey: 'CELOmitFunction', label: 'CEL Omit Function', sort: 0, uiType: 'Switch', description: 'omit()' },
  { jsonKey: 'DeletionPolicy', label: 'DeletionPolicy', sort: 1, uiType: 'Switch', validate: { defaultValue: true } },
];

describe('switch map', () => {
  it('is drawn for a SwitchMap, or a map of bools', () => {
    expect(isSwitchMap({ jsonKey: 'g', label: '', sort: 0, uiType: 'SwitchMap' })).to.equal(true);
    const bools = { jsonKey: 'v', label: '', sort: 0, uiType: 'Switch' };
    expect(isSwitchMap({ jsonKey: 'g', label: '', sort: 0, uiType: 'KV', additionalParameter: bools })).to.equal(true);
    const strings = { jsonKey: 'v', label: '', sort: 0, uiType: 'Input' };
    expect(isSwitchMap({ jsonKey: 'g', label: '', sort: 0, uiType: 'KV', additionalParameter: strings })).to.equal(
      false
    );
    expect(isSwitchMap({ jsonKey: 'g', label: '', sort: 0, uiType: 'Group' })).to.equal(false);
  });

  it('lists the named switches first, then the others set', () => {
    const rows = switchRows(known, { zeta: true, DeletionPolicy: false, alpha: false });
    expect(rows.map((r) => [r.key, r.on, r.named])).to.deep.equal([
      ['CELOmitFunction', false, true],
      ['DeletionPolicy', false, true],
      ['alpha', false, false],
      ['zeta', true, false],
    ]);
    expect(rows[0].label).to.equal('CEL Omit Function');
    expect(rows[0].description).to.equal('omit()');
  });

  it('shows an unset named switch at its default', () => {
    const rows = switchRows(known, undefined);
    expect(rows.map((r) => r.on)).to.deep.equal([false, true]);
  });

  it('writes one switch, keeping the others', () => {
    expect(withSwitch({ a: true }, 'b', false)).to.deep.equal({ a: true, b: false });
    expect(withSwitch(undefined, 'a', true)).to.deep.equal({ a: true });
  });

  it('removes a switch, and the map once it is empty', () => {
    expect(withoutSwitch({ a: true, b: false }, 'b')).to.deep.equal({ a: true });
    expect(withoutSwitch({ a: true }, 'a')).to.equal(undefined);
  });

  it('adds a name only when it is new and well formed', () => {
    const rows = switchRows(known, { zeta: true });
    expect(canAddSwitch('NewGate', rows)).to.equal(true);
    expect(canAddSwitch('zeta', rows)).to.equal(false);
    expect(canAddSwitch('DeletionPolicy', rows)).to.equal(false);
    expect(canAddSwitch('', rows)).to.equal(false);
    expect(canAddSwitch('has space', rows)).to.equal(false);
  });
});
