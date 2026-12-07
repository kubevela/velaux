import { expect } from 'chai';

import { lifecycleOf } from '../definitionLifecycle';

describe('definitionLifecycle', () => {
  it('says nothing of a definition in use', () => {
    expect(lifecycleOf({})).to.equal(undefined);
  });
  it('names a retired definition, whatever else it carries', () => {
    expect(lifecycleOf({ retired: true, deprecated: true })).to.deep.equal({
      label: 'Retired',
      newUse: 'refused-retired',
    });
  });
  it('says who left a deprecated definition out, and that new uses are refused', () => {
    expect(lifecycleOf({ deprecated: true, deprecatedBy: 'fluxcd@4.0.0' })).to.deep.equal({
      label: 'Deprecated',
      newUse: 'refused',
      by: 'fluxcd@4.0.0',
    });
  });
  it('says when new uses are still admitted', () => {
    expect(lifecycleOf({ deprecated: true, deprecatedPermitted: true })).to.deep.equal({
      label: 'Deprecated',
      newUse: 'warned',
    });
  });
});
