import { expect } from 'chai';

import { parametersText, triggerText } from '../addonDrift';

describe('triggerText', () => {
  it('names the drawer action for an addon VelaUX or the CLI installed', () => {
    expect(triggerText({ kind: 'AddonUpgrade' })).to.equal('Upgrade');
    expect(triggerText({ kind: 'AddonEnableChangedParameters' })).to.equal('Saving changed properties');
  });
  it('names the owning application', () => {
    const application = { namespace: 'team-a', name: 'platform' };
    expect(triggerText({ kind: 'ComponentChange', application })).to.equal(
      'A change to the addon component of team-a/platform'
    );
    expect(triggerText({ kind: 'ApplicationRestart', application })).to.equal('A workflow restart of team-a/platform');
    expect(triggerText({ kind: 'DefinitionChange', application })).to.equal(
      'A definition change, as team-a/platform auto-updates'
    );
  });
  it('shows an unknown kind as it is', () => {
    expect(triggerText({ kind: 'Something' })).to.equal('Something');
  });
});

describe('parametersText', () => {
  it('lists the values sorted, as the CLI does', () => {
    expect(parametersText({ versioned: true, provider: 'gcp' })).to.equal('provider=gcp, versioned=true');
  });
  it('writes a list or struct as JSON', () => {
    expect(parametersText({ zones: ['a', 'b'], tags: { team: 'x' } })).to.equal('tags={"team":"x"}, zones=["a","b"]');
  });
  it('is empty for none', () => {
    expect(parametersText(undefined)).to.equal('');
    expect(parametersText({})).to.equal('');
  });
});
