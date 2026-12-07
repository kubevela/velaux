import React from 'react';

import type { Release } from '@velaux/data';

// stepTone is how far a release got with step i.
const stepTone = (r: Release, i: number) => {
  if (r.state === 'failed' && i === r.step) {
    return 'failed';
  }
  if (i <= r.step) {
    return 'done';
  }
  if (r.state !== 'stopped' && r.state !== 'done' && i === r.step + 1) {
    return 'next';
  }
  return 'todo';
};

// ReleaseProgress is the release path as a row of steps, filled as far as
// the release has gone.
export const ReleaseProgress = ({ release }: { release: Release }) => (
  <ol className="release-progress">
    {release.steps.map((s, i) => (
      <li key={s.name} className={`release-progress-step tone-${stepTone(release, i)}`} title={s.labels.join(', ')}>
        <span className="release-progress-dot" />
        {s.name}
      </li>
    ))}
  </ol>
);
