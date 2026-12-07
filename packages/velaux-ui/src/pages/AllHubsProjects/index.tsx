import { Loading, Table } from '@alifd/next';
import React from 'react';

import type { Project } from '@velaux/data';
import { HubBadge, HubFilterBar, HubWarnings, hubHref, HubReadProgress } from '../../components/AllHubs';
import { HubPageMore, usePagedAllHubs } from '../../components/AllHubs/paged';
import { ListTitle } from '../../components/ListTitle';
import i18n from '../../i18n';
import { Translation } from '../../components/Translation';
import { momentDate } from '../../utils/common';
import { locale } from '../../utils/locale';

// AllHubsProjects is every hub's projects, laid out as a hub's own Projects
// page. The same name on two hubs is two projects.
const AllHubsProjects = () => {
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
  } = usePagedAllHubs<Project>('projects');
  const { Column } = Table;
  return (
    <div>
      <ListTitle title="Projects" subTitle="Every hub's projects, as you see them on each hub." />
      <HubWarnings hubs={hubs} />
      <HubFilterBar
        hubs={options}
        hub={hub}
        setHub={setHub}
        query={query}
        setQuery={setQuery}
        hubLabels={hubLabels}
        setHubLabels={setHubLabels}
        onRefresh={reload}
      />
      <HubReadProgress progress={progress} hubs={hubs} />
      <Loading visible={loading} style={{ width: '100%' }}>
        <Table
          locale={locale().Table}
          className="customTable"
          dataSource={shown.map((r) => ({ ...r.item, key: `${r.hub.name}/${r.item.name}`, hubRef: r.hub }))}
          primaryKey="key"
        >
          <Column
            title={<Translation>Name</Translation>}
            dataIndex="name"
            cell={(v: string, i: number, r: any) => <a href={hubHref(r.hubRef.name, `/projects/${v}/summary`)}>{v}</a>}
          />
          <Column
            title={<Translation>Hub</Translation>}
            dataIndex="key"
            cell={(v: string, i: number, r: any) => <HubBadge hub={r.hubRef} />}
          />
          <Column title={<Translation>Alias</Translation>} dataIndex="alias" />
          <Column title={<Translation>Description</Translation>} dataIndex="description" />
          <Column
            title={<Translation>Create Time</Translation>}
            dataIndex="createTime"
            cell={(v: string) => momentDate(v)}
          />
          <Column
            title={<Translation>Owner</Translation>}
            dataIndex="owner"
            cell={(v: Project['owner']) => (v ? (v.alias ? `${v.alias} (${v.name})` : v.name) : '')}
          />
        </Table>
      </Loading>
      <HubPageMore
        shown={shown.length}
        page={page}
        loading={loadingMore}
        onMore={more}
        noun={i18n.t('projects').toString()}
      />
    </div>
  );
};

export default AllHubsProjects;
