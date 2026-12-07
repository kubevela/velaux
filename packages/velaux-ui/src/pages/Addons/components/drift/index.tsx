import React from 'react';

import type { AddonRenderDrift } from '@velaux/data';
import { StatusBadge } from '../../../../components/StatusBadge';
import { Translation } from '../../../../components/Translation';
import i18n from '../../../../i18n';
import { triggerText } from '../../../../utils/addonDrift';

import '../plan/index.less';

// AddonDriftCard is how the cluster has changed since the addon last rendered,
// whether the next render would fail on it, and what renders it next. Nothing
// re-renders on its own, and the cluster never changes the addon's plan.
export const AddonDriftCard = (props: { drift?: AddonRenderDrift; error?: string }) => {
  const { drift, error } = props;
  if (!drift && !error) {
    return null;
  }
  return (
    <div className="addon-plan">
      <div className="addon-plan-header">
        <span className="addon-plan-heading">
          <Translation>Cluster changed since this addon rendered</Translation>
        </span>
        {drift?.unmet && <StatusBadge tone="failed" label="next render fails" />}
      </div>
      {error && <div className="addon-plan-error">{error}</div>}
      {drift && (
        <div>
          <div className="addon-plan-section">
            <div className="addon-plan-title">
              <Translation>Changes</Translation>
            </div>
            {drift.changes.map((c) => (
              <div className="addon-plan-row" key={c.fact}>
                <span className="addon-plan-name">{c.fact}</span>
                <span className="addon-plan-detail">
                  {c.from} → {c.to}
                </span>
              </div>
            ))}
          </div>
          {drift.unmet && (
            <div className="addon-plan-section">
              <div className="addon-plan-title">
                <Translation>Requirements</Translation>
              </div>
              <div className="addon-plan-row">
                <span className="addon-plan-name">{drift.unmet}</span>
                <StatusBadge tone="failed" label="Incompatible" />
              </div>
            </div>
          )}
          {drift.appliesAt.length > 0 && (
            <div className="addon-plan-checked">
              <Translation>Applies at</Translation>: {drift.appliesAt.map((t) => i18n.t(triggerText(t))).join('; ')}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
