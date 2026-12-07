import type { Release, ReleaseConflict } from '@velaux/data';

/** NextMove is what a release can do next, and the conflicts in its way. */
export interface NextMove {
  move: 'deploy' | 'promote';
  label: string;
  step: number;
  blockedBy: ReleaseConflict[];
}

// nextMove is a release's next move: deploy to the first step, promote to
// the next, or retry the step it failed on; nothing once done or stopped.
export const nextMove = (r: Release): NextMove | undefined => {
  let next: Omit<NextMove, 'blockedBy'>;
  switch (r.state) {
    case 'staged':
      next = { move: 'deploy', label: `Deploy to ${r.steps[0]?.name}`, step: 0 };
      break;
    case 'deployed':
      next = { move: 'promote', label: `Promote to ${r.steps[r.step + 1]?.name}`, step: r.step + 1 };
      break;
    case 'failed':
      next = { move: 'promote', label: `Retry ${r.steps[r.step]?.name}`, step: r.step };
      break;
    default:
      return undefined;
  }
  const blockedBy = r.conflicts.filter((c) => !c.acknowledgedBy && (c.step === next.step || c.step === -1));
  return { ...next, blockedBy };
};
