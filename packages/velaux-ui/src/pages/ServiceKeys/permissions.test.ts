import 'mocha';
import { assert } from 'chai';

import { heldToText, keyKinds, keySetChoices, keySetLabel } from './permissions';

const set = (name: string, alias?: string, builtIn?: boolean) => ({ name, alias, builtIn, rules: [], grants: 0 });

describe('key permission sets', () => {
  const sets = [
    set('team-ops', 'Team ops'),
    set('hubs-read', 'Hubs (read)', true),
    set('applications-read', 'Applications (read)', true),
    set('projects-read', 'Projects (read)', true),
  ];

  it('offers the built-in key sets first, then the rest by name', () => {
    const offered = keySetChoices([...sets, set('a-team', 'A team')], true).map((c) => c.value);
    assert.deepEqual(offered.slice(0, 3), ['applications-read', 'projects-read', 'clusters-read']);
    assert.deepEqual(offered.slice(-2), ['a-team', 'team-ops']);
  });

  it('offers the built-in key sets to someone who cannot list sets', () => {
    assert.deepEqual(
      keySetChoices([], false).map((c) => c.value),
      ['applications-read', 'projects-read', 'clusters-read', 'definitions-read', 'addons-read', 'definitions-write']
    );
  });

  it('offers the hub sets only on a Global Portal', () => {
    assert.notInclude(
      keySetChoices(sets, false).map((c) => c.value),
      'hubs-read'
    );
  });

  it('names a set by its alias, or its name', () => {
    assert.equal(keySetLabel(sets, 'team-ops'), 'Team ops');
    assert.equal(keySetLabel([], 'applications-read'), 'Applications (read)', 'a built-in before the sets load');
    assert.equal(keySetLabel(sets, 'gone-since'), 'gone-since');
  });

  it('names what a key is held to: its sets, then its own rules', () => {
    const rule = { resources: ['cluster:*'], actions: ['list'] };
    assert.equal(heldToText(sets, ['team-ops'], []), 'Team ops');
    assert.equal(heldToText(sets, ['applications-read'], [rule]), 'Applications (read), and 1 rule of its own');
    assert.equal(heldToText(sets, [], [rule, rule]), '2 rules of its own');
  });
});

describe('keyKinds', () => {
  it('offers a portal key on a hub only to whoever may set the portal trust', () => {
    assert.deepEqual(keyKinds(false, true), ['personal', 'service', 'portal']);
    assert.deepEqual(keyKinds(false, false), ['personal', 'service']);
  });

  it('lists an ordinary kind first, so a new key starts as one', () => {
    assert.equal(keyKinds(false, true)[0], 'personal');
    assert.equal(keyKinds(false, true, { personalKeysOff: true })[0], 'service');
    assert.equal(keyKinds(false, true, { personalKeysOff: true, serviceKeysOff: true })[0], 'portal');
  });

  it('never offers one on a Global Portal', () => {
    assert.deepEqual(keyKinds(true, true), ['personal', 'service']);
  });

  it('leaves out a kind switched off here', () => {
    assert.deepEqual(keyKinds(false, true, { personalKeysOff: true }), ['service', 'portal']);
    assert.deepEqual(keyKinds(true, true, { personalKeysOff: true, serviceKeysOff: true }), []);
  });
});
