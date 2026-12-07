import { Select } from '@alifd/next';
import React, { useEffect, useState } from 'react';
import { AiOutlineGlobal } from 'react-icons/ai';

import type { Hub, ListHubsResponse } from '@velaux/data';
import { rootGet } from '../../api/request';
import { hubOptions, hubText, matches, useHubGroupBy, useHubSearch } from '../AllHubs';
import i18n from '../../i18n';
import { allHubsPath, hubBase, hubPathFromAllHubs, switchHubPath, whenServerMode } from '../../utils/hubBase';
import { locale } from '../../utils/locale';
import './index.less';

// allHubs is every hub at once: the portal's All Hubs pages.
const allHubs = '__all__';

// group is a hub's value of the label key the portal groups hubs by.
const group = (h: Hub, key: string) => (key && h.labels?.[key]) || '';

// label is a hub in the list, under its group's heading, with the KubeVela it
// runs on; value is the chosen hub, with its group, in the closed picker.
const label = (h: Hub) => (
  <span className="hub-picker-option">
    <span>{h.alias || h.name}</span>
    {h.health?.kubeVelaVersion && <span className="hub-picker-version">{h.health.kubeVelaVersion}</span>}
  </span>
);

const value = (h: Hub, key: string) => (
  <span>
    {h.alias || h.name}
    {group(h, key) && <span className="hub-picker-region">{group(h, key)}</span>}
  </span>
);

// HubPicker switches between the hubs a portal serves, and its All Hubs pages.
// Hubs are grouped by the portal's chosen label, and searched by name, labels or version.
export const HubPicker = () => {
  const current = hubBase().replace('/hubs/', '');
  const [portal, setPortal] = useState(false);
  const [hubs, setHubs] = useState<Hub[]>([]);
  const hubSearch = useHubSearch();
  const groupBy = useHubGroupBy();

  useEffect(() => {
    whenServerMode().then((mode) => setPortal(mode === 'portal'));
  }, []);

  useEffect(() => {
    if (!current && !portal) {
      return;
    }
    rootGet('/api/v1/hubs').then((res: ListHubsResponse) =>
      setHubs(((res && res.hubs) || []).filter((h) => !h.closed))
    );
  }, [current, portal]);

  if ((!current && !portal) || hubs.length === 0) {
    return null;
  }
  return (
    <Select
      className="hub-picker"
      label={<AiOutlineGlobal className="hub-picker-icon" />}
      value={current || allHubs}
      {...hubSearch.selectProps}
      dataSource={[
        ...[
          {
            label: <span className="hub-picker-all">{i18n.t('All hubs').toString()}</span>,
            value: allHubs,
            text: i18n.t('All hubs').toString(),
          },
        ].filter((o) => matches(o, hubSearch.search)),
        ...hubOptions(
          hubs,
          (h) => ({
            label: label(h),
            value: h.name,
            text: hubText(h, h.health?.kubeVelaVersion),
          }),
          hubSearch.search,
          groupBy
        ),
      ]}
      locale={locale().Select}
      autoWidth={false}
      popupStyle={{ minWidth: 280 }}
      valueRender={(item: { value: string; label: React.ReactNode }) => {
        const h = hubs.find((x) => x.name === item.value);
        if (h) {
          return value(h, groupBy);
        }
        return item.value === allHubs ? i18n.t('All hubs').toString() : item.label;
      }}
      onChange={(to: string) => {
        // A full load: the router, API client and plugins all read the hub from the address.
        const path = window.location.pathname;
        if (to === allHubs) {
          if (current) {
            window.location.assign(allHubsPath(path));
          }
        } else if (to && to !== current) {
          window.location.assign(current ? switchHubPath(path, to) : hubPathFromAllHubs(path, to));
        }
      }}
      aria-label={i18n.t('Hub').toString()}
    />
  );
};
