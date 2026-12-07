import { Card, Message, Switch } from '@alifd/next';
import React, { useState } from 'react';

import type { SystemInfo } from '@velaux/data';
import { setExperimentalFeature } from '../../../api/system_config';
import { ExperimentalTag } from '../../../components/ExperimentalTag';
import Item from '../../../components/Item';
import { Translation } from '../../../components/Translation';
import { offeredExperimental } from '../../../utils/experimental';
import { locale } from '../../../utils/locale';
import './experimental.less';

// ExperimentalCard switches a Global Portal's experimental features on and
// off. Switching one off hides it and keeps what it holds. A feature whose
// gate VelaUX was started without is not offered.
export const ExperimentalCard = ({ systemInfo }: { systemInfo: SystemInfo }) => {
  const [on, setOn] = useState<string[]>(systemInfo.experimentalFeatures || []);
  const shown = offeredExperimental(systemInfo.experimentalAvailable);
  if (shown.length === 0) {
    return null;
  }
  const toggle = (feature: string, enabled: boolean) =>
    setExperimentalFeature(feature, enabled).then((res: SystemInfo) => {
      if (!res) {
        return;
      }
      setOn(res.experimentalFeatures || []);
      Message.success(enabled ? 'Switched on; reloading' : 'Switched off; reloading');
      // The menu is laid out once, as the page loads.
      setTimeout(() => window.location.reload(), 800);
    });
  return (
    <Card
      style={{ marginBottom: '16px' }}
      locale={locale().Card}
      contentHeight="auto"
      title={<Translation>Experimental features</Translation>}
    >
      <p className="experimental-intro">
        Experimental features are off until switched on here, and may change. Switching one off hides it and keeps what
        it holds.
      </p>
      {shown.map((f) => (
        <Item
          key={f.name}
          label={
            <span>
              <Translation>{f.label}</Translation>
              <ExperimentalTag small />
            </span>
          }
          value={
            <div className="experimental-feature">
              <Switch
                id={`experimental-${f.name}`}
                size="medium"
                checked={on.includes(f.name)}
                onChange={(v: boolean) => toggle(f.name, v)}
              />
              <span className="experimental-description">{f.description}</span>
            </div>
          }
        />
      ))}
    </Card>
  );
};
