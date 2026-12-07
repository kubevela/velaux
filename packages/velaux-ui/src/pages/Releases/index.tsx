import { Button, Tab, Table } from '@alifd/next';
import { routerRedux } from 'dva/router';
import { connect } from 'dva';
import React, { useEffect, useState } from 'react';

import type { Release, ReleaseStep } from '@velaux/data';
import { getHubSettings } from '../../api/hub';
import { listReleases } from '../../api/release';
import { ListTitle } from '../../components/ListTitle';
import Permission from '../../components/Permission';
import { ExperimentalTag } from '../../components/ExperimentalTag';
import { Translation } from '../../components/Translation';
import { momentDate } from '../../utils/common';
import { ExperimentalReleases, isExperimentalOn, whenExperimentalKnown } from '../../utils/experimental';
import { locale } from '../../utils/locale';
import { kindLabel } from './kind';
import { PathDialog } from './PathDialog';
import { ReleaseProgress } from './Progress';
import { Registries } from './Registries';
import { ReleaseStateBadge } from './State';
import { StageDialog } from './StageDialog';
import { Watches } from './Watches';
import './index.less';

// Releases is the portal's release path and every release along it, newest
// first, with the watches that stage new versions and the registries they read.
const Releases = connect()(({ dispatch }: { dispatch: (a: unknown) => void }) => {
  const [releases, setReleases] = useState<Release[]>([]);
  const [path, setPath] = useState<ReleaseStep[]>([]);
  const [loading, setLoading] = useState(false);
  const [staging, setStaging] = useState(false);
  const [editingPath, setEditingPath] = useState(false);
  const open = (id: string) => dispatch(routerRedux.push(`/all/releases/${id}`));

  const load = () => {
    setLoading(true);
    getHubSettings().then((s) => setPath(s.releasePath || []));
    listReleases()
      .then((res) => res && setReleases(res.releases || []))
      .finally(() => setLoading(false));
  };
  // on is unknown until the server has said which experimental features are on.
  const [on, setOn] = useState<boolean>();
  useEffect(() => {
    whenExperimentalKnown().then(() => {
      const enabled = isExperimentalOn(ExperimentalReleases);
      setOn(enabled);
      if (enabled) {
        load();
      }
    });
  }, []);

  if (on === undefined) {
    return null;
  }
  if (!on) {
    return (
      <div className="releases">
        <ListTitle title="Rollouts" badge={<ExperimentalTag />} />
        <p className="releases-off">
          Rollouts is an experimental feature that is switched off. An admin can switch it on under Experimental
          features in Platform settings.
        </p>
      </div>
    );
  }

  return (
    <div className="releases">
      <ListTitle
        title="Rollouts"
        badge={<ExperimentalTag />}
        subTitle="Changes sent to the Global Portal are staged, then deployed to the first step and promoted along the path."
        extButtons={[
          <Permission key="stage" request={{ resource: 'release:*', action: 'create' }} project="">
            <Button type="primary" onClick={() => setStaging(true)} disabled={path.length === 0}>
              <Translation>Stage a rollout</Translation>
            </Button>
          </Permission>,
        ]}
      />
      <div className="release-path">
        <span className="release-path-title">
          <Translation>Rollout path</Translation>
        </span>
        {path.length === 0 ? (
          <span className="releases-muted">
            <Translation>No path yet. Rollouts need one before anything can be staged.</Translation>
          </span>
        ) : (
          <ol className="release-path-steps">
            {path.map((s) => (
              <li key={s.name}>
                <strong>{s.name}</strong>
                {s.labels.map((l) => (
                  <code key={l}>{l}</code>
                ))}
              </li>
            ))}
          </ol>
        )}
        <Permission request={{ resource: 'hub:*', action: 'update' }} project="">
          <Button text type="primary" id="edit-path" onClick={() => setEditingPath(true)}>
            <Translation>{path.length ? 'Edit path' : 'Set the path'}</Translation>
          </Button>
        </Permission>
      </div>
      <Tab shape="wrapped" unmountInactiveTabs>
        <Tab.Item title="Rollouts" key="releases">
          <Table
            locale={locale().Table}
            dataSource={releases}
            primaryKey="id"
            loading={loading}
            hasBorder={false}
            onRowClick={(r: Release) => open(r.id)}
            rowProps={() => ({ className: 'releases-row' })}
            emptyContent={
              <span>
                <Translation>No rollouts yet.</Translation>
              </span>
            }
          >
            <Table.Column
              title={<Translation>Rollout</Translation>}
              cell={(_: unknown, i: number, r: Release) => (
                <div>
                  <strong>{r.name}</strong> <code className="releases-version">{r.version}</code>
                  <div className="releases-muted">
                    {kindLabel(r)} · {r.id}
                    {r.watch && ` · from watch ${r.watch}`}
                  </div>
                </div>
              )}
            />
            <Table.Column
              title={<Translation>State</Translation>}
              cell={(_: unknown, i: number, r: Release) => <ReleaseStateBadge release={r} />}
            />
            <Table.Column
              title={<Translation>Path</Translation>}
              cell={(_: unknown, i: number, r: Release) => <ReleaseProgress release={r} />}
            />
            <Table.Column
              title={<Translation>Staged</Translation>}
              cell={(_: unknown, i: number, r: Release) => (
                <div>
                  {r.stagedBy}
                  <div className="releases-muted">{momentDate(r.createTime)}</div>
                </div>
              )}
            />
          </Table>
        </Tab.Item>
        <Tab.Item title="Watches" key="watches">
          <Watches open={open} />
        </Tab.Item>
        <Tab.Item title="Registries" key="registries">
          <Registries />
        </Tab.Item>
      </Tab>
      {staging && <StageDialog onClose={() => setStaging(false)} onStaged={(r) => open(r.id)} />}
      {editingPath && (
        <PathDialog
          path={path}
          onClose={() => setEditingPath(false)}
          onSaved={(p) => {
            setPath(p);
            setEditingPath(false);
          }}
        />
      )}
    </div>
  );
});

export default Releases;
