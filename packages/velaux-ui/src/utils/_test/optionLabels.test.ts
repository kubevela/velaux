import { expect } from 'chai';

import { labelledOptions } from '../optionLabels';

describe('option labels', () => {
  const options = [
    { label: 'initialOnlyNoReset', value: 'initialOnlyNoReset' },
    { label: 'always', value: 'always' },
  ];

  it('shows the label a +ui:optionLabel hint names, and the value otherwise', () => {
    const param = { style: { optionLabels: { initialOnlyNoReset: 'Set once, never reset' } } };
    expect(labelledOptions(param, options)).to.deep.equal([
      { label: 'Set once, never reset', value: 'initialOnlyNoReset' },
      { label: 'always', value: 'always' },
    ]);
  });

  it('matches a number or boolean choice by its written value', () => {
    const param = { style: { optionLabels: { '3': 'Three replicas', true: 'On' } } };
    expect(
      labelledOptions(param, [
        { label: '3', value: 3 },
        { label: 'true', value: true },
      ])
    ).to.deep.equal([
      { label: 'Three replicas', value: 3 },
      { label: 'On', value: true },
    ]);
  });

  it('leaves the options as they are without the hint', () => {
    expect(labelledOptions({}, options)).to.equal(options);
  });
});
