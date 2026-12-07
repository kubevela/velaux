import { expect } from 'chai';

import { conditionsHold, visibleValues, withDefaults } from '../conditions';

const read = (values: Record<string, any>) => (key: string) => values[key];

describe('conditions', () => {
  it('holds with no conditions', () => {
    expect(conditionsHold(undefined, read({}))).to.equal(true);
    expect(conditionsHold([], read({}))).to.equal(true);
  });

  it('compares a value', () => {
    const c = [{ jsonKey: 'installWith', value: 'vela' }];
    expect(conditionsHold(c, read({ installWith: 'vela' }))).to.equal(true);
    expect(conditionsHold(c, read({ installWith: 'flux' }))).to.equal(false);
  });

  it('reads a bool by its truth', () => {
    const shown = [{ jsonKey: 'pullRequest', value: true }];
    const hidden = [{ jsonKey: 'pullRequest', op: '!=' as const, value: true }];
    expect(conditionsHold(shown, read({ pullRequest: true }))).to.equal(true);
    expect(conditionsHold(shown, read({ pullRequest: false }))).to.equal(false);
    expect(conditionsHold(shown, read({}))).to.equal(false);
    expect(conditionsHold(hidden, read({}))).to.equal(true);
    expect(conditionsHold(hidden, read({ pullRequest: true }))).to.equal(false);
  });

  it('matches one of a list', () => {
    const c = [{ jsonKey: 'expose', op: 'in' as const, value: ['ingress', 'gateway'] }];
    expect(conditionsHold(c, read({ expose: 'gateway' }))).to.equal(true);
    expect(conditionsHold(c, read({ expose: 'node-port' }))).to.equal(false);
  });

  it('needs every condition to hold', () => {
    const c = [
      { jsonKey: 'pullRequest', value: true },
      { jsonKey: 'installWith', op: 'in' as const, value: ['vela', 'flux'] },
    ];
    expect(conditionsHold(c, read({ pullRequest: true, installWith: 'flux' }))).to.equal(true);
    expect(conditionsHold(c, read({ pullRequest: true, installWith: 'argo' }))).to.equal(false);
  });

  it('fails on any disable condition that matches', () => {
    const c = [{ jsonKey: 'mode', value: 'off', action: 'disable' as const }];
    expect(conditionsHold(c, read({ mode: 'off' }))).to.equal(false);
    expect(conditionsHold(c, read({ mode: 'on' }))).to.equal(false);
  });

  it('reads an unset field as its default', () => {
    const schema = [
      { jsonKey: 'adminAccount', label: '', sort: 0, uiType: 'Switch', validate: { defaultValue: true } },
      { jsonKey: 'installWith', label: '', sort: 0, uiType: 'Select', validate: { defaultValue: 'vela' } },
    ];
    expect(withDefaults(schema, {})).to.deep.equal({ adminAccount: true, installWith: 'vela' });
    expect(withDefaults(schema, { adminAccount: false })).to.deep.equal({ adminAccount: false, installWith: 'vela' });
  });

  it('leaves out the values of fields that are not shown', () => {
    const schema = [
      { jsonKey: 'installWith', label: '', sort: 0, uiType: 'Select' },
      {
        jsonKey: 'releaseName',
        label: '',
        sort: 0,
        uiType: 'Input',
        conditions: [{ jsonKey: 'installWith', value: 'vela' }],
      },
    ];
    const values = { installWith: 'flux', releaseName: 'mine' };
    expect(visibleValues(schema, values, read(values))).to.deep.equal({ installWith: 'flux' });
    const shown = { installWith: 'vela', releaseName: 'mine' };
    expect(visibleValues(schema, shown, read(shown))).to.deep.equal(shown);
  });

  it('keeps values the schema does not name', () => {
    const values = { extra: 1 };
    expect(visibleValues([], values, read(values))).to.deep.equal(values);
  });
});
