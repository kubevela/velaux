import { Input, Loading, Select } from '@alifd/next';
import React, { useMemo, useState } from 'react';
import { AiOutlineReload, AiOutlineSearch } from 'react-icons/ai';

import type { AllHubsApplicationsResponse, ApplicationBase, HubApplication } from '@velaux/data';
import { ListTitle } from '../../components/ListTitle';
import { RowAction } from '../../components/RowAction';
import { Translation } from '../../components/Translation';
import i18n from '../../i18n';
import { locale } from '../../utils/locale';
import type { ShowMode } from '../ApplicationList';
import type { HealthFilter } from '../ApplicationList/components/AppStatus/health';
import type { HubRef } from '../../components/AllHubs';
import {
  HubLabelSelect,
  HubReadProgress,
  HubWarnings,
  hubOptions,
  hubRefOf,
  hubText,
  useHubGroupBy,
  useHubSearch,
} from '../../components/AllHubs';
import { HubPageMore, useDebounced, useHubDirectory, useHubPages } from '../../components/AllHubs/paged';
import CardContent from '../ApplicationList/components/CardContent';
import { HealthChips } from '../ApplicationList/components/HealthChips';
import '../ApplicationList/components/SelectSearch/index.less';

const hubLabel = (h: { name: string; alias?: string }) => h.alias || h.name;


// AllHubsApplications is every hub's applications as one list, laid out as a
// hub's own Applications page. Each hub is read as the signed-in user, so it
// shows only what that user may see there.
const AllHubsApplications = () => {
  const hubSearch = useHubSearch();
  const groupBy = useHubGroupBy();
  const [hubLabels, setHubLabels] = useState<string[]>([]);
  const [hub, setHub] = useState<string | undefined>();
  const [query, setQuery] = useState('');
  const [labels, setLabels] = useState<string[]>([]);
  const [health, setHealth] = useState<HealthFilter>('all');
  const q = useDebounced(query);
  const { rows, hubs, page, progress, loading, loadingMore, more, reload } = useHubPages<
    AllHubsApplicationsResponse,
    HubApplication
  >(
    '/api/v1/all/applications',
    {
      hub,
      hubLabels: hubLabels.join(',') || undefined,
      q: q.trim() || undefined,
      labels: labels.join(',') || undefined,
      health: health === 'all' ? undefined : health,
    },
    (r) => r.applications || []
  );
  const hubChoices = useHubDirectory(hubs);
  const [showMode, setShowMode] = useState<ShowMode>(() =>
    localStorage.getItem('application-list-mode') === 'table' ? 'table' : 'card'
  );

  // refs gives each listed application its hub, for the shared card and table.
  const refs = useMemo(() => {
    const byName = new Map(hubs.map((h) => [h.name, h]));
    const m = new Map<ApplicationBase, HubRef>();
    rows.forEach((r) => {
      const h = byName.get(r.hub);
      m.set(r.application, {
        ...(h ? hubRefOf(h, groupBy) : { name: r.hub, label: hubLabel({ name: r.hub, alias: r.hubAlias }) }),
        envClusters: r.envClusters,
      });
    });
    return m;
  }, [rows, hubs, groupBy]);

  const allLabels = page?.labels || [];

  const pickMode = (mode: ShowMode) => {
    setShowMode(mode);
    if (mode) {
      localStorage.setItem('application-list-mode', mode);
    }
  };

  return (
    <div>
      <ListTitle
        title="Applications"
        subTitle="Every hub's applications, as you see them on each hub. Open one to work on it in its hub."
      />

      <HubWarnings hubs={hubs} />

      <div className="app-filter-bar">
        <Input
          innerBefore={<AiOutlineSearch className="app-filter-bar-search-icon" />}
          hasClear
          placeholder={i18n.t('Search by name or description').toString()}
          onChange={(v: string) => setQuery(v)}
          value={query}
          className="app-filter-bar-search"
        />
        <Select
          locale={locale().Select}
          mode="single"
          label={i18n.t('Hub').toString()}
          placeholder={i18n.t('All').toString()}
          onChange={(v: string) => setHub(v || undefined)}
          {...hubSearch.selectProps}
          dataSource={hubOptions(
            hubChoices,
            (h) => ({
              label: h.readAt ? `${hubLabel(h)} (${h.count})` : hubLabel(h),
              value: h.name,
              text: hubText(h),
            }),
            hubSearch.search,
            groupBy
          )}
          className="app-filter-bar-select all-hubs-hub-filter"
          hasClear
          value={hub}
        />
        <HubLabelSelect hubs={hubChoices} value={hubLabels} onChange={setHubLabels} />
        <Select
          hasClear
          label={i18n.t('Labels').toString()}
          placeholder={i18n.t('All').toString()}
          onChange={(v: string[]) => setLabels(v || [])}
          showSearch
          mode="multiple"
          value={labels}
          className="app-filter-bar-select labels"
          dataSource={allLabels.map((l) => ({ label: l, value: l }))}
        />
        <div className="app-filter-bar-actions">
          <RowAction icon={<AiOutlineReload />} label="Refresh" onClick={reload} />
          <div className="app-filter-bar-mode" role="group" aria-label="View">
            <button
              type="button"
              className={showMode == 'card' ? 'active' : ''}
              aria-pressed={showMode == 'card'}
              onClick={() => pickMode('card')}
            >
              <Translation>Card</Translation>
            </button>
            <button
              type="button"
              className={showMode == 'table' ? 'active' : ''}
              aria-pressed={showMode == 'table'}
              onClick={() => pickMode('table')}
            >
              <Translation>Table</Translation>
            </button>
          </div>
        </div>
      </div>

      <HubReadProgress progress={progress} hubs={hubs} />

      <HealthChips
        counts={(page?.health || { all: 0 }) as Partial<Record<HealthFilter, number>>}
        value={health}
        onChange={setHealth}
      />

      <Loading visible={loading} style={{ width: '100%' }}>
        <CardContent
          applications={rows.map((r) => r.application)}
          hubOf={(a) => refs.get(a)}
          showMode={showMode}
          clickLabelFilter={(l) => setLabels(labels.includes(l) ? labels : [...labels, l])}
          editAppPlan={() => {}}
          deleteAppPlan={() => {}}
          setVisible={() => {}}
        />
      </Loading>
      <HubPageMore
        shown={rows.length}
        page={page}
        loading={loadingMore}
        onMore={more}
        noun={i18n.t('applications').toString()}
      />
    </div>
  );
};

export default AllHubsApplications;
