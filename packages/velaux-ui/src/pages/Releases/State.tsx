import React from 'react';

import type { Release } from '@velaux/data';
import { StatusBadge } from '../../components/StatusBadge';
import { nextMove } from './next';

// ReleaseStateBadge is where a release stands, saying when conflicts hold it.
export const ReleaseStateBadge = ({ release: r }: { release: Release }) => {
  const at = r.steps[r.step]?.name;
  const blocked = (nextMove(r)?.blockedBy.length || 0) > 0;
  switch (r.state) {
    case 'staged':
      return blocked ? <StatusBadge tone="suspended" label="Staged, conflicts" /> : <StatusBadge tone="neutral" label="Staged" />;
    case 'deployed':
      return <StatusBadge tone={blocked ? 'suspended' : 'progressing'} label={`On ${at}${blocked ? ', conflicts' : ''}`} />;
    case 'failed':
      return <StatusBadge tone="unhealthy" label={`Failed on ${at}`} />;
    case 'done':
      return <StatusBadge tone="healthy" label="Done" />;
    default:
      return <StatusBadge tone="neutral" label="Stopped" />;
  }
};
