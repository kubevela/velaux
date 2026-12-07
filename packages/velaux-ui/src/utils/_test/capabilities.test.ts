import { expect } from 'chai';

import { allCapabilities, capabilitiesOf } from '../capabilities';

describe('controller capabilities', () => {
  it('are what system_info reports', () => {
    const caps = {
      velaCoreVersion: '1.10.10',
      reconcileInterval: false,
      workflowRestart: false,
      workflowLoops: false,
      globalSharedWorkflows: false,
    };
    expect(capabilitiesOf({ capabilities: caps })).to.deep.equal(caps);
  });

  it('assume what a server does not report', () => {
    const caps = { velaCoreVersion: '1.11.2', reconcileInterval: true, workflowRestart: false } as any;
    expect(capabilitiesOf({ capabilities: caps })).to.deep.equal({
      ...caps,
      workflowLoops: true,
      globalSharedWorkflows: true,
    });
  });

  it('are all assumed from a server that reports none', () => {
    expect(capabilitiesOf({})).to.deep.equal(allCapabilities);
    expect(capabilitiesOf(undefined)).to.deep.equal(allCapabilities);
  });
});
