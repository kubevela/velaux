import { expect } from 'chai';

import { stepTypeInitials, stepTypeName } from '../stepTypeName';

describe('step type name', () => {
  it('names a crate step as an Application writes it, and any other by its name', () => {
    expect(stepTypeName({ name: 'datadog-v1alpha1-mute', type: 'datadog/v1alpha1/mute' })).to.equal(
      'datadog/v1alpha1/mute'
    );
    expect(stepTypeName({ name: 'notification' })).to.equal('notification');
    expect(stepTypeName({ name: 'notification', type: '' })).to.equal('notification');
  });

  it('takes initials from the name, past a crate and its line', () => {
    expect(stepTypeInitials('datadog/v1alpha1/monitor-gate')).to.equal('MG');
    expect(stepTypeInitials('datadog/v1alpha1/mute')).to.equal('M');
    expect(stepTypeInitials('apply-object')).to.equal('AO');
    expect(stepTypeInitials('step-group')).to.equal('SG');
  });
});
