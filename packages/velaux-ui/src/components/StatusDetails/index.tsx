import React from 'react';

import type { ComponentStatus } from '@velaux/data';

import { detailEntries, statusTraits } from '../../utils/status';
import type { DetailEntry, TraitState } from '../../utils/status';
import { StatusBadge } from '../StatusBadge';
import type { Tone } from '../StatusBadge';
import { Translation } from '../Translation';

import './index.less';

export function DetailList(props: { entries: DetailEntry[] }) {
  return (
    <dl className="status-details-list">
      {props.entries.map((entry) => (
        <React.Fragment key={entry.key}>
          <dt>{entry.key}</dt>
          <dd>{entry.value}</dd>
        </React.Fragment>
      ))}
    </dl>
  );
}

const traitBadges: Record<TraitState, { tone: Tone; label: string }> = {
  healthy: { tone: 'healthy', label: 'Healthy' },
  pending: { tone: 'progressing', label: 'Pending' },
  unhealthy: { tone: 'unhealthy', label: 'Unhealthy' },
};

// StatusDetails shows the details a component's definition reports in
// status.details, and each trait's health, message and details.
export const StatusDetails = (props: { status: ComponentStatus }) => {
  const componentEntries = detailEntries(props.status.details);
  const traits = statusTraits(props.status);
  return (
    <div className="status-details">
      {componentEntries.length > 0 && (
        <div className="status-details-section">
          <div className="status-details-title">
            <Translation>Component</Translation>
          </div>
          <DetailList entries={componentEntries} />
        </div>
      )}
      {traits.map((trait, index) => (
        <div className="status-details-section" key={`${trait.type}-${index}`}>
          <div className="status-details-title">
            <span>
              <Translation>Trait</Translation>: {trait.type}
            </span>
            <StatusBadge tone={traitBadges[trait.state].tone} label={traitBadges[trait.state].label} />
          </div>
          {trait.message && <div className="status-details-message">{trait.message}</div>}
          {trait.entries.length > 0 && <DetailList entries={trait.entries} />}
        </div>
      ))}
    </div>
  );
};
