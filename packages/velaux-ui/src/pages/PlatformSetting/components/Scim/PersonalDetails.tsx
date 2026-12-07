import { Button, Checkbox, Dialog, Message, Select, Switch } from '@alifd/next';
import React, { useEffect, useState } from 'react';

import type { ScimSettings, ScimSettingsResponse } from '@velaux/data';
import { getScimSettings, updateScimSettings } from '../../../../api/scim';
import { Translation } from '../../../../components/Translation';
import i18n from '../../../../i18n';
import { locale } from '../../../../utils/locale';
import { erasures, onDeleteChoices, scimFields } from './scim';

const draftOf = (s: ScimSettingsResponse): ScimSettings => ({
  storeDetails: s.storeDetails,
  fields: s.fields || [],
  onDelete: s.onDelete,
});

const same = (a: ScimSettings, b: ScimSettings) =>
  a.storeDetails === b.storeDetails &&
  a.onDelete === b.onDelete &&
  [...a.fields].sort().join() === [...b.fields].sort().join();

// PersonalDetails sets which personal details SCIM keeps of the people it
// provisions, and what a provider's delete leaves of them.
export const PersonalDetails = () => {
  const [saved, setSaved] = useState<ScimSettingsResponse>();
  const [draft, setDraft] = useState<ScimSettings>();

  useEffect(() => {
    getScimSettings().then((res) => {
      if (res) {
        setSaved(res);
        setDraft(draftOf(res));
      }
    });
  }, []);
  if (!saved || !draft) {
    return null;
  }

  const write = () =>
    updateScimSettings(draft).then((res) => {
      if (res) {
        setSaved(res);
        setDraft(draftOf(res));
        Message.success(i18n.t('SCIM settings saved').toString());
      }
    });
  const save = () => {
    const lost = erasures(saved, draft);
    if (lost.length === 0) {
      write();
      return;
    }
    Dialog.confirm({
      title: i18n.t('Erase personal details?').toString(),
      content: (
        <div className="scim-erase">
          <p>
            <Translation>These are erased from every user as soon as you save, and cannot be got back:</Translation>
          </p>
          <ul>
            {lost.map((e) => (
              <li key={e.field}>
                <Translation>{e.label}</Translation>: {e.users} {i18n.t(e.users === 1 ? 'user' : 'users').toString()}
              </li>
            ))}
          </ul>
        </div>
      ),
      onOk: write,
      locale: locale().Dialog,
    });
  };

  const toggleField = (field: string, on: boolean) =>
    setDraft({ ...draft, fields: on ? [...draft.fields, field] : draft.fields.filter((f) => f !== field) });

  return (
    <div className="scim-details">
      <h4>
        <Translation>Personal details</Translation>
      </h4>
      <p className="scim-note">
        <Translation>
          {
            "VelaUX always keeps a provisioned user's display name, email and groups. Anything more the identity provider sends is kept only where you switch it on here; the rest is dropped as it arrives."
          }
        </Translation>
      </p>
      <div className="scim-details-row">
        <Switch
          aria-label="Store personal details"
          checked={draft.storeDetails}
          onChange={(on: boolean) => setDraft({ ...draft, storeDetails: on })}
        />
        <span>
          <Translation>Store personal details</Translation>
        </span>
      </div>
      <div className="scim-details-fields">
        {scimFields.map(({ field, label }) => (
          <Checkbox
            key={field}
            checked={draft.fields.includes(field)}
            disabled={!draft.storeDetails}
            onChange={(on: boolean) => toggleField(field, on)}
          >
            <Translation>{label}</Translation>
            {(saved.held[field] || 0) > 0 && (
              <span className="scim-held">
                {' '}
                ({saved.held[field]} {i18n.t(saved.held[field] === 1 ? 'user' : 'users').toString()})
              </span>
            )}
          </Checkbox>
        ))}
      </div>
      <div className="scim-details-row">
        <span className="scim-label">
          <Translation>When the identity provider deletes a user</Translation>
        </span>
        <Select
          aria-label="When the identity provider deletes a user"
          value={draft.onDelete}
          onChange={(v: string) => setDraft({ ...draft, onDelete: v })}
          dataSource={onDeleteChoices.map((c) => ({ label: i18n.t(c.label).toString(), value: c.value }))}
          locale={locale().Select}
        />
      </div>
      <p className="scim-note">
        <Translation>
          A deleted user is disabled and kept, so they come back as themselves. Mask also hides who they were, showing
          their name and email as K*** T*** and k***@example.com until the provider brings them back.
        </Translation>
      </p>
      <Button type="primary" onClick={save} disabled={same(draft, draftOf(saved))}>
        <Translation>Save</Translation>
      </Button>
    </div>
  );
};
