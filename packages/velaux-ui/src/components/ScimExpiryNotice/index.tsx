import { Button, Dialog, Message, Select } from '@alifd/next';
import { connect } from 'dva';
import { Link } from 'dva/router';
import React, { useEffect, useState } from 'react';

import type { LoginUserInfo, ScimSecret } from '@velaux/data';
import { createScimSecret, listScimSecrets } from '../../api/scim';
import { CreatedSecret } from '../../pages/PlatformSetting/components/Scim/CreatedSecret';
import {
  canGenerate,
  expiresAtFor,
  expiryChoices,
  scimExpiry,
  secretsChanged,
} from '../../pages/PlatformSetting/components/Scim/scim';
import type { ScimExpiry } from '../../pages/PlatformSetting/components/Scim/scim';
import { Translation } from '../Translation';
import i18n from '../../i18n';
import { locale } from '../../utils/locale';
import { checkPermission } from '../../utils/permission';
import './index.less';

const shownKey = 'velaux.scimExpiryShown';

// signIn is this sign-in, as the end of its token, so the dialog shows once
// per sign-in and again after the next.
const signIn = () => (localStorage.getItem('token') || '').slice(-16);

const when = (d: Date) => d.toLocaleString();

const text = (e: Exclude<ScimExpiry, { state: 'ok' }>) =>
  e.state === 'ended'
    ? `SCIM has stopped: its last secret ended on ${when(
        e.endsAt
      )}, so the identity provider can no longer add, change or remove users and groups here.`
    : `SCIM's last secret ends on ${when(
        e.endsAt
      )}. After that the identity provider can no longer add, change or remove users and groups here.`;

// ScimExpiryNotice tells whoever manages SCIM that its last secret is about to
// end, or has: in a dialog once per sign-in, where a new secret can be made
// there and then, and a banner on every page until a newer secret is in place.
const Notice = (props: { userInfo?: LoginUserInfo }) => {
  const [secrets, setSecrets] = useState<ScimSecret[]>([]);
  const [expiry, setExpiry] = useState<ScimExpiry>({ state: 'ok' });
  const [open, setOpen] = useState(false);
  const [expiryDays, setExpiryDays] = useState(expiryChoices[1].value);
  const [created, setCreated] = useState<string>();
  const manages = checkPermission({ resource: 'systemSetting', action: 'update' }, '', props.userInfo);

  useEffect(() => {
    if (!manages) {
      return;
    }
    const check = () =>
      listScimSecrets().then((res) => {
        if (!res || res.behindPortal) {
          return;
        }
        const next = scimExpiry(res.secrets || [], new Date());
        setSecrets(res.secrets || []);
        setExpiry(next);
        if (next.state !== 'ok' && localStorage.getItem(shownKey) !== signIn()) {
          localStorage.setItem(shownKey, signIn());
          setOpen(true);
        }
      });
    check();
    window.addEventListener(secretsChanged, check);
    return () => window.removeEventListener(secretsChanged, check);
  }, [manages]);

  const close = () => {
    setOpen(false);
    setCreated(undefined);
  };
  const generate = () =>
    createScimSecret({ expiresAt: expiresAtFor(expiryDays, new Date()) }).then((res) => {
      if (res) {
        setCreated(res.secret);
        window.dispatchEvent(new Event(secretsChanged));
      }
    });

  const room = canGenerate(secrets, new Date());
  const dialog = (
    <Dialog
      visible={open}
      title={
        created ? (
          <Translation>Copy the secret now</Translation>
        ) : expiry.state === 'ended' ? (
          <Translation>SCIM has stopped</Translation>
        ) : (
          <Translation>SCIM secret ending soon</Translation>
        )
      }
      style={{ width: 640 }}
      onClose={close}
      footer={
        created || !room ? (
          <Button type="primary" onClick={close}>
            <Translation>OK</Translation>
          </Button>
        ) : (
          <span className="scim-expiry-actions">
            <Select
              aria-label="Expires"
              value={expiryDays}
              onChange={(v: number) => setExpiryDays(v)}
              dataSource={expiryChoices.map((c) => ({ label: i18n.t(c.label).toString(), value: c.value }))}
              locale={locale().Select}
            />
            <Button type="primary" onClick={generate}>
              <Translation>Generate new secret</Translation>
            </Button>
            <Button onClick={close}>
              <Translation>Later</Translation>
            </Button>
          </span>
        )
      }
      locale={locale().Dialog}
    >
      <div className="scim-expiry-dialog">
        {created ? (
          <>
            <CreatedSecret secret={created} />
            <p>
              <Translation>
                Paste it into the identity provider, then revoke the old secret in Platform Settings.
              </Translation>
            </p>
          </>
        ) : (
          <>
            {expiry.state !== 'ok' && <p>{text(expiry)}</p>}
            {room ? (
              <p>
                <Translation>
                  Generate a new secret, paste it into the identity provider, then revoke the old one. Two secrets work
                  at once, so nothing stops in between.
                </Translation>
              </p>
            ) : (
              <p>
                <Translation>Two secrets are already live. Revoke one in</Translation>{' '}
                <Link to="/settings" onClick={close}>
                  Platform Settings
                </Link>{' '}
                <Translation>to make a new one.</Translation>
              </p>
            )}
          </>
        )}
      </div>
    </Dialog>
  );

  if (expiry.state === 'ok') {
    return dialog;
  }
  return (
    <>
      <Message type={expiry.state === 'ended' ? 'error' : 'warning'} className="scim-expiry-banner">
        {text(expiry)} <Link to="/settings">Rotate it in Platform Settings</Link>.
      </Message>
      {dialog}
    </>
  );
};

export const ScimExpiryNotice = connect((store: any) => ({ userInfo: store.user.userInfo }))(Notice);
