import { Loading, Table } from '@alifd/next';
import React from 'react';

import type { AddonBaseStatus } from '@velaux/data';
import type { HubRef } from '../../components/AllHubs';
import type { HubGroupRow } from '../../components/AllHubs/paged';
import { HubPageMore, usePagedHubGroups } from '../../components/AllHubs/paged';
import { hasLabels } from '../../utils/hubReads';
import { HubFilterBar, HubList, HubWarnings, hubHref, HubReadProgress } from '../../components/AllHubs';
import { ListTitle } from '../../components/ListTitle';
import i18n from '../../i18n';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import { locale } from '../../utils/locale';

type Row = HubGroupRow<AddonBaseStatus>;

// AllHubsAddons is each enabled addon once, with the hubs it is on and the
// version on each.
const AllHubsAddons = () => {
  const {
    hubs,
    shown,
    options,
    progress,
    loading,
    loadingMore,
    more,
    page,
    reload,
    hub,
    setHub,
    hubLabels,
    setHubLabels,
    query,
    setQuery,
  } = usePagedHubGroups<AddonBaseStatus>('addons');
  const rows = shown;
  // inScope is the hubs read, and answered, that the hub label filter keeps.
  const inScope = hubs.filter((h) => !h.error && !h.pending && hasLabels(h, hubLabels));
  const reachable = inScope.length;

  const { Column } = Table;
  return (
    <div>
      <ListTitle title="Addons" subTitle="Each addon enabled on a hub, with its version on every hub it is on." />
      <HubWarnings hubs={hubs} />
      <HubFilterBar
        hubs={options}
        hub={hub}
        setHub={setHub}
        query={query}
        setQuery={setQuery}
        hubLabels={hubLabels}
        setHubLabels={setHubLabels}
        placeholder="Search by name"
        onRefresh={reload}
      />
      <HubReadProgress progress={progress} hubs={hubs} />
      <Loading visible={loading} style={{ width: '100%' }}>
        <Table locale={locale().Table} className="customTable" dataSource={rows} primaryKey="name">
          <Column title={<Translation>Addon</Translation>} dataIndex="name" />
          <Column
            title={<Translation>Enabled on</Translation>}
            dataIndex="on"
            cell={(on: Row['on'], i: number, r: Row) => {
              const href = (h: HubRef) => hubHref(h.name, `/addons/${r.name}`);
              if (r.versions.length < 2) {
                return <HubList hubs={on} href={href} />;
              }
              return (
                <div className="all-hubs-by-version">
                  {r.versions.map((version) => (
                    <div key={version.id}>
                      <code>{version.id}</code>
                      <HubList hubs={version.hubs} href={href} />
                    </div>
                  ))}
                </div>
              );
            }}
          />
          <Column
            title={<Translation>Across hubs</Translation>}
            dataIndex="versions"
            cell={(v: Row['versions'], i: number, r: Row) => {
              if (v.length > 1) {
                return <StatusBadge tone="unhealthy" label="Versions differ" />;
              }
              if (!hub && r.on.length < reachable) {
                return <StatusBadge tone="suspended" label={`On ${r.on.length} of ${reachable}`} />;
              }
              return <StatusBadge tone="healthy" label="Same" />;
            }}
          />
        </Table>
      </Loading>
      <HubPageMore
        shown={rows.length}
        page={page}
        loading={loadingMore}
        onMore={more}
        noun={i18n.t('addons').toString()}
      />
    </div>
  );
};

export default AllHubsAddons;
