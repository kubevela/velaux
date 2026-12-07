import { Button, Dialog, Input, Message, NumberPicker, Select, Table } from '@alifd/next';
import React, { useEffect, useState } from 'react';
import { AiOutlineDelete } from 'react-icons/ai';

import type { ArtifactRegistry, CreateReleaseWatchRequest, ReleaseWatch, User } from '@velaux/data';
import {
  checkReleaseWatch,
  createReleaseWatch,
  deleteReleaseWatch,
  listArtifactRegistries,
  listReleaseWatches,
  stageWatchedVersion,
} from '../../api/release';
import { getUserList } from '../../api/users';
import Permission from '../../components/Permission';
import { Translation } from '../../components/Translation';
import { momentDate } from '../../utils/common';
import { locale } from '../../utils/locale';
import { kindLabel } from './kind';

type Props = {
  open: (release: string) => void;
};

// Watches is the release watches: each reads an OCI repository and stages a
// release of every new addon or crate version, for people to deploy.
export const Watches = (props: Props) => {
  const [watches, setWatches] = useState<ReleaseWatch[]>([]);
  const [loading, setLoading] = useState(false);
  const [adding, setAdding] = useState(false);
  const [staging, setStaging] = useState<ReleaseWatch>();
  const load = () => {
    setLoading(true);
    listReleaseWatches()
      .then((res) => res && setWatches(res.watches || []))
      .finally(() => setLoading(false));
  };
  useEffect(load, []);
  const check = (w: ReleaseWatch) =>
    checkReleaseWatch(w.name).then((res) => {
      if (!res) {
        return;
      }
      if (res.lastRelease && res.lastRelease !== w.lastRelease) {
        Message.success(`Staged ${res.lastVersion}`);
      }
      load();
    });
  const remove = (name: string) => deleteReleaseWatch(name).then((res) => res && load());

  return (
    <div>
      <div className="releases-tab-bar">
        <span className="releases-muted">
          Each watch stages a rollout of every new version it finds. Deploying and promoting stay with people.
        </span>
        <Permission request={{ resource: 'releaseWatch:*', action: 'create' }} project="">
          <Button type="primary" id="add-watch" onClick={() => setAdding(true)}>
            <Translation>Add a watch</Translation>
          </Button>
        </Permission>
      </div>
      <Table
        locale={locale().Table}
        dataSource={watches}
        primaryKey="name"
        loading={loading}
        hasBorder={false}
        emptyContent={<span>No watches yet.</span>}
      >
        <Table.Column
          title={<Translation>Watch</Translation>}
          cell={(_: unknown, i: number, w: ReleaseWatch) => (
            <div>
              <strong>{w.name}</strong>
              <div className="releases-muted">
                {kindLabel({ kind: w.kind, type: w.kind })} {w.artifact} · as {w.runAs}
              </div>
            </div>
          )}
        />
        <Table.Column
          title={<Translation>Repository</Translation>}
          cell={(_: unknown, i: number, w: ReleaseWatch) => (
            <div>
              <code>
                {w.registry}/{w.repository}
              </code>
              <div className="releases-muted">
                {w.range ? `versions ${w.range}` : 'every release version'} · hubs pull from {w.hubRegistry}
              </div>
            </div>
          )}
        />
        <Table.Column
          title={<Translation>Latest staged</Translation>}
          cell={(_: unknown, i: number, w: ReleaseWatch) => (
            <div>
              {w.lastVersion ? (
                <a onClick={() => w.lastRelease && props.open(w.lastRelease)}>
                  <code className="releases-version">{w.lastVersion}</code> {w.lastRelease}
                </a>
              ) : (
                <span className="releases-muted">nothing yet</span>
              )}
              {w.lastError && <div className="watch-error">{w.lastError}</div>}
            </div>
          )}
        />
        <Table.Column
          title={<Translation>Checked</Translation>}
          cell={(_: unknown, i: number, w: ReleaseWatch) => (
            <div>
              {w.lastChecked ? momentDate(w.lastChecked) : 'not yet'}
              <div className="releases-muted">every {Math.round(w.intervalSeconds / 60)} min</div>
            </div>
          )}
        />
        <Table.Column
          cell={(_: unknown, i: number, w: ReleaseWatch) => (
            <div className="watch-actions">
              <Permission request={{ resource: `releaseWatch:${w.name}`, action: 'update' }} project="">
                <Button text type="primary" onClick={() => check(w)}>
                  <Translation>Check now</Translation>
                </Button>
              </Permission>
              <Permission request={{ resource: 'release:*', action: 'create' }} project="">
                <Button text type="primary" onClick={() => setStaging(w)}>
                  <Translation>Stage a version</Translation>
                </Button>
              </Permission>
              <Permission request={{ resource: `releaseWatch:${w.name}`, action: 'delete' }} project="">
                <Button text aria-label={`Remove ${w.name}`} onClick={() => remove(w.name)}>
                  <AiOutlineDelete />
                </Button>
              </Permission>
            </div>
          )}
        />
      </Table>
      {adding && (
        <WatchDialog
          onClose={() => setAdding(false)}
          onAdded={() => {
            setAdding(false);
            load();
          }}
        />
      )}
      {staging && <StageVersionDialog watch={staging} onClose={() => setStaging(undefined)} onStaged={props.open} />}
    </div>
  );
};

const WatchDialog = (props: { onClose: () => void; onAdded: () => void }) => {
  const [req, setReq] = useState<CreateReleaseWatchRequest>({
    name: '',
    registry: '',
    kind: 'addon',
    artifact: '',
    hubRegistry: '',
    runAs: '',
  });
  const [registries, setRegistries] = useState<ArtifactRegistry[]>([]);
  const [accounts, setAccounts] = useState<User[]>([]);
  useEffect(() => {
    listArtifactRegistries().then((res) => res && setRegistries(res.registries || []));
    getUserList({ name: '' }).then(
      (res: { users?: User[] }) => res && setAccounts((res.users || []).filter((u) => u.service))
    );
  }, []);
  const set = (change: Partial<CreateReleaseWatchRequest>) => setReq({ ...req, ...change });
  const save = () => createReleaseWatch(req).then((res) => res && props.onAdded());
  return (
    <Dialog
      v2
      visible
      width={620}
      title="Add a watch"
      onClose={props.onClose}
      locale={locale().Dialog}
      footer={
        <Button id="save-watch" type="primary" onClick={save}>
          <Translation>Add</Translation>
        </Button>
      }
    >
      <div className="releases-form">
        <label>Name</label>
        <Input
          aria-label="Name"
          placeholder="observability"
          value={req.name}
          onChange={(v: string) => set({ name: v })}
        />
        <label>Watches</label>
        <div className="releases-form-row">
          <Select
            aria-label="Kind"
            value={req.kind}
            dataSource={[
              { label: 'Addon', value: 'addon' },
              { label: 'Crate', value: 'crate' },
            ]}
            onChange={(v: 'addon' | 'crate') => set({ kind: v })}
            style={{ width: 110 }}
          />
          <Input
            aria-label="Artifact"
            placeholder="its name"
            value={req.artifact}
            onChange={(v: string) => set({ artifact: v })}
            style={{ flex: 1 }}
          />
        </div>
        <label>Registry</label>
        <div className="releases-form-row">
          <Select
            aria-label="Registry"
            placeholder="a registry"
            value={req.registry}
            dataSource={registries.map((r) => ({ label: `${r.name} (${r.url})`, value: r.name }))}
            onChange={(v: string) => set({ registry: v })}
            style={{ flex: 1 }}
          />
          <Input
            aria-label="Repository"
            placeholder={req.artifact || 'repository'}
            value={req.repository}
            onChange={(v: string) => set({ repository: v || undefined })}
            style={{ width: 180 }}
          />
        </div>
        <label>Versions</label>
        <Input
          aria-label="Range"
          placeholder="every release version, or a range like ^1.4"
          value={req.range}
          onChange={(v: string) => set({ range: v || undefined })}
        />
        <label>Hubs pull from</label>
        <Input
          aria-label="Hub registry"
          placeholder={`each hub's ${req.kind} registry, by name`}
          value={req.hubRegistry}
          onChange={(v: string) => set({ hubRegistry: v })}
        />
        <label>Stages as</label>
        <Select
          aria-label="Run as"
          placeholder="a service account"
          value={req.runAs}
          dataSource={accounts.map((u) => ({ label: u.alias ? `${u.alias} (${u.name})` : u.name, value: u.name }))}
          onChange={(v: string) => set({ runAs: v })}
        />
        <label>Check every</label>
        <div className="releases-form-row">
          <NumberPicker
            aria-label="Minutes"
            min={1}
            value={(req.intervalSeconds || 300) / 60}
            onChange={(v: number) => set({ intervalSeconds: v * 60 })}
          />
          <span className="releases-muted">minutes</span>
        </div>
      </div>
    </Dialog>
  );
};

const StageVersionDialog = (props: {
  watch: ReleaseWatch;
  onClose: () => void;
  onStaged: (release: string) => void;
}) => {
  const [version, setVersion] = useState('');
  const stage = () => stageWatchedVersion(props.watch.name, version).then((res) => res && props.onStaged(res.id));
  return (
    <Dialog
      v2
      visible
      width={420}
      title={`Stage a version of ${props.watch.artifact}`}
      onClose={props.onClose}
      locale={locale().Dialog}
      footer={
        <Button type="primary" onClick={stage} disabled={!version}>
          <Translation>Stage</Translation>
        </Button>
      }
    >
      <p className="releases-muted">Any version the repository holds, older ones too. It is staged as you.</p>
      <Input aria-label="Version" placeholder="1.4.2" value={version} onChange={(v: string) => setVersion(v)} />
    </Dialog>
  );
};
