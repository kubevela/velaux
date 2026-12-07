import { expect } from 'chai';

import { chosenOption, keepForOption, optionParams, splitOptions } from '../oneOf';

const options = [
  { label: 'GitOps', keys: ['gitops', 'note'] },
  { label: 'Steps', keys: ['steps', 'note'] },
  { label: 'Task', keys: ['task'], advanced: true },
];

describe('one of', () => {
  it('splits the common options from the rarer ones', () => {
    const { common, more } = splitOptions(options);
    expect(common.map((o) => o.label)).to.deep.equal(['GitOps', 'Steps']);
    expect(more.map((o) => o.label)).to.deep.equal(['Task']);
  });

  it('chooses the option the value was written for', () => {
    expect(chosenOption(options, { steps: [], note: 'x' })?.label).to.equal('Steps');
    expect(chosenOption(options, { task: { name: 'a' } })?.label).to.equal('Task');
    expect(chosenOption(options, { note: 'x' })?.label).to.equal('GitOps');
  });

  it('starts on the first common option', () => {
    expect(chosenOption(options, undefined)?.label).to.equal('GitOps');
    expect(chosenOption(options, {})?.label).to.equal('GitOps');
    expect(chosenOption([], {})).to.equal(undefined);
  });

  it('keeps only what the new option shares', () => {
    expect(keepForOption({ gitops: { repoURL: 'r' }, note: 'x' }, options[1])).to.deep.equal({ note: 'x' });
    expect(keepForOption({ gitops: { repoURL: 'r' } }, options[2])).to.deep.equal({});
    expect(keepForOption(undefined, options[0])).to.deep.equal({});
  });

  it('shows the fields of the chosen option, in its order', () => {
    const params = ['gitops', 'steps', 'note', 'task'].map((k) => ({ jsonKey: k, label: k, sort: 0, uiType: 'Input' }));
    expect(optionParams(params, options[1], options).map((p) => p.jsonKey)).to.deep.equal(['steps', 'note']);
  });

  it('requires the field that makes the option what it is', () => {
    const params = ['gitops', 'steps', 'note', 'task'].map((k) => ({
      jsonKey: k,
      label: k,
      sort: 0,
      uiType: 'Group',
      validate: { required: false },
    }));
    const shown = optionParams(params, options[0], options);
    expect(shown.map((p) => [p.jsonKey, !!p.validate?.required])).to.deep.equal([
      ['gitops', true],
      ['note', false],
    ]);
    expect(params[0].validate.required).to.equal(false, 'the schema itself is left alone');
  });
});
