import { expect } from 'chai';

import type { Release } from '@velaux/data';
import { nextMove } from '../../pages/Releases/next';

const release = (over: Partial<Release>): Release => ({
  id: 'r1',
  kind: 'definition',
  type: 'trait',
  name: 'scaler',
  version: 'abc',
  state: 'staged',
  step: -1,
  steps: [
    { name: 'dev', labels: ['env=dev'], hubs: [] },
    { name: 'prod', labels: ['env=prod'], hubs: [] },
  ],
  conflicts: [],
  stagedBy: 'gormlaith',
  ...over,
});

describe('nextMove', () => {
  it('deploys a staged release to the first step', () => {
    expect(nextMove(release({}))).to.deep.include({ move: 'deploy', label: 'Deploy to dev', step: 0, blockedBy: [] });
  });

  it('promotes a deployed release to the next step', () => {
    expect(nextMove(release({ state: 'deployed', step: 0 }))).to.deep.include({ move: 'promote', label: 'Promote to prod', step: 1 });
  });

  it('retries the step a release failed on', () => {
    expect(nextMove(release({ state: 'failed', step: 1 }))).to.deep.include({ move: 'promote', label: 'Retry prod', step: 1 });
  });

  it('offers nothing once done or stopped', () => {
    expect(nextMove(release({ state: 'done', step: 1 }))).to.equal(undefined);
    expect(nextMove(release({ state: 'stopped' }))).to.equal(undefined);
  });

  it('is blocked by the conflicts on its step and on every step, until acknowledged', () => {
    const next = nextMove(
      release({
        conflicts: [
          { id: 'in-flight/r0', kind: 'in-flight', step: -1, detail: 'r0' },
          { id: 'drift/eu', kind: 'drift', hub: 'eu', step: 0, detail: 'x', acknowledgedBy: 'iarlaith' },
          { id: 'drift/us', kind: 'drift', hub: 'us', step: 1, detail: 'x' },
        ],
      })
    );
    expect(next?.blockedBy.map((c) => c.id)).to.deep.equal(['in-flight/r0']);
  });
});
