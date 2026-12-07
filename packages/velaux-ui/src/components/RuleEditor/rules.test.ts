import 'mocha';
import { assert } from 'chai';

import { blankRule, fromDraft, fromDrafts, toDraft } from './rules';

describe('rule drafts', () => {
  it('reads resources as typed, by commas or spaces', () => {
    assert.deepEqual(fromDraft({ resources: 'cluster:*, definition:*  addon:*', actions: ['list'], effect: 'Allow' }), {
      resources: ['cluster:*', 'definition:*', 'addon:*'],
      actions: ['list'],
      effect: undefined,
    });
  });

  it('keeps a deny, and round-trips a rule', () => {
    const rule = { resources: ['cluster:*'], actions: ['list'], effect: 'Deny' };
    assert.deepEqual(fromDraft(toDraft(rule)), rule);
  });

  it('leaves out drafts with no resources or actions', () => {
    assert.deepEqual(
      fromDrafts([
        { resources: ' ', actions: ['list'], effect: 'Allow' },
        { ...blankRule(), actions: [] },
      ]),
      []
    );
    assert.lengthOf(fromDrafts([blankRule()]), 1);
  });
});
