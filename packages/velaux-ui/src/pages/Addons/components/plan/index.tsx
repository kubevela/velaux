import React from 'react';
import { Loading } from '@alifd/next';

import type { AddonPlan, AddonPlanRow, AddonPlanStatus } from '@velaux/data';
import { StatusBadge } from '../../../../components/StatusBadge';
import type { Tone } from '../../../../components/StatusBadge';
import { Translation } from '../../../../components/Translation';
import i18n from '../../../../i18n';
import { parametersText } from '../../../../utils/addonDrift';

import './index.less';

const tones: Record<AddonPlanStatus, Tone> = {
  install: 'healthy',
  installed: 'healthy',
  met: 'healthy',
  skip: 'progressing',
  incompatible: 'failed',
};

const labels: Record<AddonPlanStatus, string> = {
  install: 'Install',
  installed: 'Installed',
  met: 'Met',
  skip: 'Skip',
  incompatible: 'Incompatible',
};

const Row = (props: { row: AddonPlanRow; prefix?: string; nested?: boolean }) => {
  const { row } = props;
  return (
    <div className={props.nested ? 'addon-plan-row nested' : 'addon-plan-row'}>
      <span className="addon-plan-name">
        {props.prefix && <span className="addon-plan-prefix">{i18n.t(props.prefix)} </span>}
        {row.name}
        {row.detail && <span className="addon-plan-detail">{row.detail}</span>}
        {row.parameters && (
          <span className="addon-plan-detail">
            {i18n.t('parameters')} {parametersText(row.parameters)}
          </span>
        )}
      </span>
      <span tabIndex={0} title={row.reason}>
        <StatusBadge tone={tones[row.status]} label={labels[row.status]} title={row.reason} />
      </span>
    </div>
  );
};

const Section = (props: { title?: string; rows?: AddonPlanRow[] }) => {
  if (!props.rows || props.rows.length === 0) {
    return null;
  }
  return (
    <div className="addon-plan-section">
      {props.title && (
        <div className="addon-plan-title">
          <Translation>{props.title}</Translation>
        </div>
      )}
      {props.rows.map((row) => (
        <React.Fragment key={row.name}>
          <Row row={row} />
          {row.lines?.map((line) => (
            <Row key={`${row.name}/${line.name}`} row={line} prefix="API Line" nested />
          ))}
        </React.Fragment>
      ))}
    </div>
  );
};

// planSummary is the plan in one line, for beside the Enable button.
export function planSummary(plan?: AddonPlan): string {
  if (!plan || plan.error) {
    return '';
  }
  const unmet = (plan.requirements || []).filter((r) => r.status === 'incompatible').length;
  if (unmet > 0) {
    return unmet === 1
      ? i18n.t("Can't enable: a requirement is not met")
      : i18n.t("Can't enable: {{count}} requirements not met", { count: unmet });
  }
  const parts: string[] = [];
  const first = (plan.addons || []).filter((a) => a.status === 'install').map((a) => a.name);
  if (first.length > 0) {
    parts.push(i18n.t('Will enable {{addons}} first', { addons: first.join(' and ') }));
  }
  (plan.crates || []).forEach((c) => {
    const lines = (c.lines || []).filter((l) => l.status === 'install').map((l) => l.name);
    if (lines.length > 0) {
      parts.push(`${c.name} ${lines.join(', ')}`);
    }
  });
  const defs = (plan.definitions || []).filter((d) => d.status === 'install').length;
  if (defs > 0) {
    parts.push(i18n.t('{{count}} definitions', { count: defs }));
  }
  return parts.join(' · ');
}

// installs is whether a plan has any addon, crate or definition to show.
function installs(plan?: AddonPlan): boolean {
  return [plan?.addons, plan?.crates, plan?.definitions].some((rows) => (rows || []).length > 0);
}

// AddonPlanCard is what enabling the addon with the form's values needs from
// this cluster, and what it would install.
export const AddonPlanCard = (props: { plan?: AddonPlan; loading: boolean }) => {
  const { plan, loading } = props;
  const planned = plan && !plan.error;
  return (
    <Loading visible={loading} style={{ width: '100%' }}>
      {planned && plan.requirements && plan.requirements.length > 0 && (
        <div className="addon-plan">
          <div className="addon-plan-header">
            <span className="addon-plan-heading">
              <Translation>Requirements</Translation>
            </span>
            <StatusBadge
              tone={plan.ready ? 'healthy' : 'failed'}
              label={plan.ready ? 'ready to enable' : "can't enable"}
            />
          </div>
          <Section rows={plan.requirements} />
        </div>
      )}
      {(plan?.error || installs(plan)) && (
        <div className="addon-plan">
          <div className="addon-plan-header">
            <span className="addon-plan-heading">
              <Translation>What will be installed</Translation>
            </span>
          </div>
          {plan?.error && <div className="addon-plan-error">{plan.error}</div>}
          {planned && (
            <div>
              <Section title="Addons" rows={plan.addons} />
              <Section title="Crates" rows={plan.crates} />
              <Section title="Definitions" rows={plan.definitions} />
            </div>
          )}
        </div>
      )}
    </Loading>
  );
};
