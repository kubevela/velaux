import { Drawer, Loading } from '@alifd/next';
import React, { useEffect, useState } from 'react';

import type { ClusterDetail } from '@velaux/data';
import { hubClusterDetail } from '../../api/hub';
import type { HubRef } from '../../components/AllHubs';
import { HubBadge, hubHref } from '../../components/AllHubs';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import { momentDate } from '../../utils/common';
import { gibibytes } from './units';

type Props = {
  hub: HubRef;
  name: string;
  onClose: () => void;
};

// added is when a cluster was added; a hub dates its own cluster far in the
// future, to list it first, and that date is not shown.
const added = (t?: string) => (t && new Date(t).getFullYear() < 2900 ? momentDate(t) : undefined);

const Row = ({ label, children }: { label: string; children?: React.ReactNode }) =>
  children ? (
    <>
      <dt>
        <Translation>{label}</Translation>
      </dt>
      <dd>{children}</dd>
    </>
  ) : null;

// ClusterDetails is one of a hub's clusters, read from that hub as the
// signed-in user: its connection, provider, labels and what its nodes hold.
export const ClusterDetails = ({ hub, name, onClose }: Props) => {
  const [detail, setDetail] = useState<ClusterDetail>();
  const [error, setError] = useState<string>();
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    setLoading(true);
    hubClusterDetail(hub.name, name)
      .then((r) => {
        setDetail(r.cluster);
        setError(r.error);
      })
      .finally(() => setLoading(false));
  }, [hub.name, name]);

  const r = detail?.resourceInfo;
  const p = detail?.provider;
  const tone = detail?.status === 'Healthy' ? 'healthy' : detail?.status === 'Unhealthy' ? 'unhealthy' : 'neutral';
  return (
    <Drawer visible width={520} title={detail?.alias || name} onClose={onClose} className="cluster-details">
      <Loading visible={loading} style={{ width: '100%' }}>
        <div className="cluster-details-head">
          <HubBadge hub={hub} />
          {detail && <StatusBadge tone={tone} label={detail.status || 'Unknown'} />}
        </div>
        {error && (
          <p className="cluster-details-error">
            {hub.label}: {error}
          </p>
        )}
        {detail && (
          <>
            {detail.reason && <p className="cluster-details-reason">{detail.reason}</p>}
            {detail.description && <p>{detail.description}</p>}
            <dl className="cluster-details-list">
              <Row label="Name">{detail.name}</Row>
              <Row label="API server">{detail.apiServerURL && <code>{detail.apiServerURL}</code>}</Row>
              <Row label="Dashboard">
                {detail.dashboardURL && (
                  <a href={detail.dashboardURL} target="_blank" rel="noopener noreferrer">
                    {detail.dashboardURL}
                  </a>
                )}
              </Row>
              <Row label="Provider">{p?.provider}</Row>
              <Row label="Provider cluster">{p?.clusterName || p?.clusterID}</Row>
              <Row label="Region">{[p?.regionID, p?.zone].filter(Boolean).join(' / ')}</Row>
              <Row label="VPC">{p?.vpcID}</Row>
              <Row label="Added">{added(detail.createTime)}</Row>
              <Row label="Labels">
                {detail.labels && Object.keys(detail.labels).length > 0 && (
                  <span className="cluster-details-labels">
                    {Object.entries(detail.labels).map(([k, v]) => (
                      <code key={k}>
                        {k}={v}
                      </code>
                    ))}
                  </span>
                )}
              </Row>
            </dl>
            {r && (
              <section className="cluster-details-resources">
                <h4>
                  <Translation>Nodes</Translation>
                </h4>
                <p className="cluster-details-muted">
                  {r.workerNumber} worker{r.workerNumber === 1 ? '' : 's'}
                  {r.masterNumber > 0 ? `, ${r.masterNumber} control plane` : ''}
                </p>
                <table className="cluster-details-capacity">
                  <thead>
                    <tr>
                      <th />
                      <th>
                        <Translation>Capacity</Translation>
                      </th>
                      <th title="What workloads may use: capacity less what the system reserves">
                        <Translation>Allocatable</Translation>
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td>CPU</td>
                      <td>{r.cpuCapacity} cores</td>
                      <td>{r.cpuCapacity - r.cpuUsed} cores</td>
                    </tr>
                    <tr>
                      <td>Memory</td>
                      <td>{gibibytes(r.memoryCapacity)} GiB</td>
                      <td>{gibibytes(r.memoryCapacity - r.memoryUsed)} GiB</td>
                    </tr>
                    <tr>
                      <td>Pods</td>
                      <td>{r.podCapacity}</td>
                      <td>{r.podCapacity - r.podUsed}</td>
                    </tr>
                  </tbody>
                </table>
                {r.storageClassList && r.storageClassList.length > 0 && (
                  <p className="cluster-details-muted">Storage classes: {r.storageClassList.join(', ')}</p>
                )}
              </section>
            )}
          </>
        )}
        <a className="cluster-details-open" href={hubHref(hub.name, '/clusters')}>
          <Translation>Open on its hub</Translation> →
        </a>
      </Loading>
    </Drawer>
  );
};
