import { Button, Checkbox, Dialog } from '@alifd/next';
import type { AddonUpgradeCheck } from '@velaux/data';
import i18n from 'i18next';
import React, { useState } from 'react';

import { allAccepted } from '../../utils/upgradeAcknowledge';
import { locale } from '../../utils/locale';
import './index.less';

type Props = {
  addon: string;
  check: AddonUpgradeCheck;
  onAccept: (boundaries: string[]) => void;
  onClose: () => void;
};

// UpgradeAcknowledgeDialog asks the user to accept each breaking boundary an
// addon upgrade crosses, listing the definitions it leaves out that
// Applications still use.
export const UpgradeAcknowledgeDialog = (props: Props) => {
  const { addon, check, onAccept, onClose } = props;
  const [accepted, setAccepted] = useState<string[]>([]);
  const toggle = (name: string, on: boolean) =>
    setAccepted(on ? [...accepted, name] : accepted.filter((n) => n !== name));

  return (
    <Dialog
      visible
      v2
      width={600}
      className="upgrade-ack-dialog"
      title={i18n.t('This upgrade changes how {{addon}} works', { addon }).toString()}
      onClose={onClose}
      locale={locale().Dialog}
      footer={
        <div className="upgrade-ack-footer">
          <Button onClick={onClose}>{i18n.t('Cancel').toString()}</Button>
          <Button type="primary" warning disabled={!allAccepted(check, accepted)} onClick={() => onAccept(accepted)}>
            {i18n.t('Upgrade').toString()}
          </Button>
        </div>
      }
    >
      <p className="upgrade-ack-intro">
        {i18n
          .t('Upgrading from {{from}} to {{to}} crosses a breaking change. Tick each one to accept it.', {
            from: check.from,
            to: check.to,
          })
          .toString()}
      </p>
      {check.boundaries.map((b) => (
        <div className="upgrade-ack-boundary" key={b.name}>
          <Checkbox checked={accepted.includes(b.name)} onChange={(on: boolean) => toggle(b.name, on)}>
            <strong>{b.name}</strong>
            <span className="upgrade-ack-range">{i18n.t('from {{from}} to {{to}}', { from: b.from, to: b.to })}</span>
          </Checkbox>
          <div className="upgrade-ack-message">{b.message}</div>
        </div>
      ))}
      {check.definitions && check.definitions.length > 0 && (
        <div className="upgrade-ack-definitions">
          <div className="upgrade-ack-label">
            {i18n.t('It leaves out definitions these Applications still use').toString()}
          </div>
          {check.definitions.map((d) => (
            <div className="upgrade-ack-definition" key={d.kind + d.name}>
              <span className="upgrade-ack-name">{d.name}</span>
              <span className="upgrade-ack-kind">{d.kind}</span>
              <div className="upgrade-ack-apps">{(d.usedBy || []).join(', ')}</div>
            </div>
          ))}
        </div>
      )}
    </Dialog>
  );
};
