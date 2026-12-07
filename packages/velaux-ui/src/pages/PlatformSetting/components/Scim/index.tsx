import { Button, Dialog, Message, Select, Table } from '@alifd/next';
import React, { useEffect, useState } from 'react';
import CopyToClipboard from 'react-copy-to-clipboard';
import { AiOutlineCopy, AiOutlineDelete } from 'react-icons/ai';

import type { CreateScimSecretResponse, ScimSecret } from '@velaux/data';
import { createScimSecret, listScimSecrets, revokeScimSecret } from '../../../../api/scim';
import { StatusBadge } from '../../../../components/StatusBadge';
import { Translation } from '../../../../components/Translation';
import i18n from '../../../../i18n';
import { momentDate } from '../../../../utils/common';
import { locale } from '../../../../utils/locale';
import { SettingsSection } from '../SettingsSection';
import { CreatedSecret } from './CreatedSecret';
import { PersonalDetails } from './PersonalDetails';
import { canGenerate, expiresAtFor, expiryChoices, scimEndpoint, secretState, secretsChanged } from './scim';
import './index.less';

// ScimCard manages the secrets an identity provider provisions users and
// groups with over SCIM, and gives the endpoint it is pointed at.
export const ScimCard = () => {
  const [secrets, setSecrets] = useState<ScimSecret[]>([]);
  const [behindPortal, setBehindPortal] = useState(false);
  const [expiryDays, setExpiryDays] = useState(0);
  const [created, setCreated] = useState<CreateScimSecretResponse>();
  const endpoint = scimEndpoint(window.location.origin);
  const now = new Date();

  const load = () =>
    listScimSecrets().then((res) => {
      if (res) {
        setSecrets(res.secrets || []);
        setBehindPortal(!!res.behindPortal);
      }
    });
  useEffect(() => {
    load();
  }, []);

  const generate = () =>
    createScimSecret({ expiresAt: expiresAtFor(expiryDays, new Date()) }).then((res) => {
      if (res) {
        setCreated(res);
        load();
        window.dispatchEvent(new Event(secretsChanged));
      }
    });
  const revoke = (s: ScimSecret) =>
    Dialog.confirm({
      type: 'confirm',
      content: i18n.t('The identity provider stops reaching VelaUX with this secret at once. Revoke it?').toString(),
      onOk: () =>
        revokeScimSecret(s.id).then(() => {
          load();
          window.dispatchEvent(new Event(secretsChanged));
        }),
      locale: locale().Dialog,
    });

  const hint = (
    <Translation>Lets your identity provider create, disable and group users here before they sign in</Translation>
  );
  if (behindPortal) {
    return (
      <SettingsSection title={<Translation>User provisioning (SCIM)</Translation>} hint={hint}>
        <p className="scim-note">
          <Translation>
            This hub takes people and groups from its Global Portal. Point your identity provider at the portal instead.
          </Translation>
        </p>
      </SettingsSection>
    );
  }
  const room = canGenerate(secrets, now);
  return (
    <SettingsSection
      title={<Translation>User provisioning (SCIM)</Translation>}
      hint={hint}
      actions={
        <span className="scim-actions">
          <Select
            aria-label="Expires"
            value={expiryDays}
            onChange={(v: number) => setExpiryDays(v)}
            dataSource={expiryChoices.map((c) => ({ label: i18n.t(c.label).toString(), value: c.value }))}
            disabled={!room}
            locale={locale().Select}
          />
          <Button type="primary" onClick={generate} disabled={!room}>
            <Translation>Generate secret</Translation>
          </Button>
        </span>
      }
    >
      <div className="scim-endpoint">
        <span className="scim-label">
          <Translation>SCIM endpoint</Translation>
        </span>
        <code>{endpoint}</code>
        <CopyToClipboard text={endpoint} onCopy={() => Message.success('Copied')}>
          <Button text type="primary">
            <AiOutlineCopy /> <Translation>Copy</Translation>
          </Button>
        </CopyToClipboard>
      </div>
      <p className="scim-note">
        {room ? (
          <Translation>
            Give the identity provider this endpoint and a secret as its bearer token. Two secrets may work at once, so
            it can be moved to a new one before the old is revoked.
          </Translation>
        ) : (
          <Translation>Two secrets work already. Revoke one to make another.</Translation>
        )}
      </p>
      <Table dataSource={secrets} locale={locale().Table} hasBorder={false} primaryKey="id">
        <Table.Column
          title={<Translation>Secret</Translation>}
          dataIndex="id"
          cell={(v: string) => <code>vsc_{v}_…</code>}
        />
        <Table.Column
          title={<Translation>State</Translation>}
          cell={(_: unknown, __: number, s: ScimSecret) =>
            secretState(s, now) === 'live' ? (
              <StatusBadge tone="healthy" label="Live" />
            ) : (
              <StatusBadge tone="neutral" label="Expired" />
            )
          }
        />
        <Table.Column title={<Translation>Created by</Translation>} dataIndex="creator" />
        <Table.Column
          title={<Translation>Created</Translation>}
          dataIndex="createTime"
          cell={(v: string) => (v ? momentDate(v) : '')}
        />
        <Table.Column
          title={<Translation>Expires</Translation>}
          cell={(_: unknown, __: number, s: ScimSecret) => momentDate(s.expiresAt) || i18n.t('Never').toString()}
        />
        <Table.Column
          title={<Translation>Last used</Translation>}
          cell={(_: unknown, __: number, s: ScimSecret) =>
            momentDate(s.lastUsedAt) ? (
              <span>
                {momentDate(s.lastUsedAt)}
                {s.lastUsedFrom && <span className="scim-from"> {s.lastUsedFrom}</span>}
              </span>
            ) : (
              <Translation>Not yet</Translation>
            )
          }
        />
        <Table.Column
          width={60}
          cell={(_: unknown, __: number, s: ScimSecret) => (
            <Button text aria-label="Revoke" onClick={() => revoke(s)}>
              <AiOutlineDelete />
            </Button>
          )}
        />
      </Table>
      <PersonalDetails />
      <Dialog
        visible={!!created}
        title={<Translation>Copy the secret now</Translation>}
        style={{ width: 640 }}
        footerActions={['ok']}
        onOk={() => setCreated(undefined)}
        onClose={() => setCreated(undefined)}
        locale={locale().Dialog}
      >
        <CreatedSecret secret={created?.secret || ''} />
      </Dialog>
    </SettingsSection>
  );
};
