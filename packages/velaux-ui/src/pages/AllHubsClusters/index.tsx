import { Loading } from '@alifd/next';
import React, { Fragment, useState } from 'react';

import kubernetesSvg from '../../assets/kubernetes.svg';
import type { Cluster } from '@velaux/data';
import { HubBadge, HubFilterBar, HubWarnings, hubHref, HubReadProgress } from '../../components/AllHubs';
import { HubPageMore, usePagedAllHubs } from '../../components/AllHubs/paged';
import Empty from '../../components/Empty';
import { ListTitle } from '../../components/ListTitle';
import i18n from '../../i18n';
import { Chip, ResourceCard, ResourceGrid } from '../../components/ResourceCard';
import { momentDate } from '../../utils/common';
import { ClusterDetails } from './ClusterDetails';
import type { HubRef } from '../../components/AllHubs';
import './index.less';

// AllHubsClusters is the clusters every hub manages, as cards like a hub's own
// Clusters page. A cluster attached to two hubs shows once for each.
const AllHubsClusters = () => {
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
  } = usePagedAllHubs<Cluster>('clusters');
  const [open, setOpen] = useState<{ hub: HubRef; name: string }>();
  return (
    <div>
      <ListTitle
        title="Clusters"
        subTitle="The clusters every hub manages. Select one for its details; manage it on its hub."
      />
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
        {shown.length === 0 && !loading ? (
          <Empty style={{ minHeight: '400px' }} />
        ) : (
          <ResourceGrid>
            {shown.map(({ hub: h, item }) => {
              const { name, alias, status, icon, description, createTime, providerInfo } = item;
              const tone = status === 'Healthy' ? 'healthy' : status === 'Unhealthy' ? 'unhealthy' : 'neutral';
              return (
                <ResourceCard
                  key={`${h.name}/${name}`}
                  tone={tone}
                  badge={status || 'Unknown'}
                  icon={<img src={icon && icon !== 'none' ? icon : kubernetesSvg} />}
                  title={alias || name}
                  onOpen={() => setOpen({ hub: h, name })}
                  subtitle={alias && alias !== name ? name : undefined}
                  aside={<HubBadge hub={h} />}
                  description={description}
                  chips={
                    providerInfo?.provider ? (
                      <Fragment>
                        <Chip>{providerInfo.provider}</Chip>
                        {providerInfo.regionID && <Chip>{providerInfo.regionID}</Chip>}
                      </Fragment>
                    ) : undefined
                  }
                  footLeft={
                    createTime && new Date(createTime).getFullYear() < 2900 ? momentDate(createTime) : undefined
                  }
                  footRight={<a href={hubHref(h.name, '/clusters')}>On its hub →</a>}
                />
              );
            })}
          </ResourceGrid>
        )}
      </Loading>
      <HubPageMore
        shown={shown.length}
        page={page}
        loading={loadingMore}
        onMore={more}
        noun={i18n.t('clusters').toString()}
      />
      {open && <ClusterDetails hub={open.hub} name={open.name} onClose={() => setOpen(undefined)} />}
    </div>
  );
};

export default AllHubsClusters;
