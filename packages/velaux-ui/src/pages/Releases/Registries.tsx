import { Button, Checkbox, Dialog, Input, Message, Table } from '@alifd/next';
import React, { useEffect, useState } from 'react';
import { AiOutlineDelete } from 'react-icons/ai';

import type { ArtifactRegistry, CreateArtifactRegistryRequest } from '@velaux/data';
import { createArtifactRegistry, deleteArtifactRegistry, listArtifactRegistries } from '../../api/release';
import Permission from '../../components/Permission';
import { Translation } from '../../components/Translation';
import { locale } from '../../utils/locale';

// Registries is the OCI registries the Global Portal watches. Credentials go
// in and are never shown again.
export const Registries = () => {
  const [registries, setRegistries] = useState<ArtifactRegistry[]>([]);
  const [loading, setLoading] = useState(false);
  const [adding, setAdding] = useState(false);
  const load = () => {
    setLoading(true);
    listArtifactRegistries()
      .then((res) => res && setRegistries(res.registries || []))
      .finally(() => setLoading(false));
  };
  useEffect(load, []);
  const remove = (name: string) =>
    deleteArtifactRegistry(name).then((res) => {
      if (res) {
        Message.success(`Removed ${name}`);
        load();
      }
    });

  return (
    <div>
      <div className="releases-tab-bar">
        <span className="releases-muted">
          Where rollout watches look for new versions. Each hub still pulls from its own registry.
        </span>
        <Permission request={{ resource: 'artifactRegistry:*', action: 'create' }} project="">
          <Button type="primary" id="add-registry" onClick={() => setAdding(true)}>
            <Translation>Add a registry</Translation>
          </Button>
        </Permission>
      </div>
      <Table locale={locale().Table} dataSource={registries} primaryKey="name" loading={loading} hasBorder={false}>
        <Table.Column title={<Translation>Name</Translation>} dataIndex="name" />
        <Table.Column
          title={<Translation>Address</Translation>}
          cell={(_: unknown, i: number, r: ArtifactRegistry) => <code>{r.url}</code>}
        />
        <Table.Column
          title={<Translation>Credentials</Translation>}
          cell={(_: unknown, i: number, r: ArtifactRegistry) => (r.hasCredentials ? 'kept' : 'none (public)')}
        />
        <Table.Column
          cell={(_: unknown, i: number, r: ArtifactRegistry) => (
            <Permission request={{ resource: `artifactRegistry:${r.name}`, action: 'delete' }} project="">
              <Button text aria-label={`Remove ${r.name}`} onClick={() => remove(r.name)}>
                <AiOutlineDelete />
              </Button>
            </Permission>
          )}
        />
      </Table>
      {adding && (
        <RegistryDialog
          onClose={() => setAdding(false)}
          onAdded={() => {
            setAdding(false);
            load();
          }}
        />
      )}
    </div>
  );
};

const RegistryDialog = (props: { onClose: () => void; onAdded: () => void }) => {
  const [req, setReq] = useState<CreateArtifactRegistryRequest>({ name: '', url: 'oci://' });
  const set = (change: Partial<CreateArtifactRegistryRequest>) => setReq({ ...req, ...change });
  const save = () => createArtifactRegistry(req).then((res) => res && props.onAdded());
  return (
    <Dialog
      v2
      visible
      width={560}
      title="Add a registry"
      onClose={props.onClose}
      locale={locale().Dialog}
      footer={
        <Button id="save-registry" type="primary" onClick={save}>
          <Translation>Add</Translation>
        </Button>
      }
    >
      <div className="releases-form">
        <label>Name</label>
        <Input aria-label="Name" placeholder="ghcr" value={req.name} onChange={(v: string) => set({ name: v })} />
        <label>Address</label>
        <Input
          aria-label="Address"
          placeholder="oci://ghcr.io/acme"
          value={req.url}
          onChange={(v: string) => set({ url: v })}
        />
        <label>Username</label>
        <Input aria-label="Username" value={req.username} onChange={(v: string) => set({ username: v })} />
        <label>Password or token</label>
        <Input.Password aria-label="Password" value={req.password} onChange={(v: string) => set({ password: v })} />
        <span />
        <div>
          <Checkbox checked={req.plainHTTP} onChange={(v: boolean) => set({ plainHTTP: v })}>
            Plain http (this machine only)
          </Checkbox>
          <Checkbox checked={req.insecure} onChange={(v: boolean) => set({ insecure: v })}>
            Skip TLS verification
          </Checkbox>
        </div>
      </div>
    </Dialog>
  );
};
