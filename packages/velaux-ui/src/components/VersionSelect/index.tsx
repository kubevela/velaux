import { Select } from '@alifd/next';
import React, { useEffect, useState } from 'react';

import { listDefinitionRevisions } from '../../api/definitions';
import i18n from '../../i18n';
import { momentDate } from '../../utils/common';
import type { DefinitionRevision } from '../../utils/definitionVersion';
import { isNamed, latestLabel, versionLabel } from '../../utils/definitionVersion';
import { locale } from '../../utils/locale';
import { crateLineOf } from '../../utils/definitionType';
import { Translation } from '../Translation';
import './index.less';

type Props = {
  // definitionType is component, trait, policy or source.
  definitionType: string;
  // project is the application's, whose own definitions come before the
  // global ones of their name.
  project: string;
  // name is the definition chosen; there is no version to pick without one.
  name?: string;
  // value is the version pinned, or none to follow the latest.
  value?: string;
  onChange: (version?: string) => void;
  disabled?: boolean;
};

// latest is the select's value for following the definition's latest version.
const latest = '';

// VersionSelect picks the version of a definition a type is pinned to. Pinning
// is optional, and recommended outside a crate: a type that follows the latest
// changes when the definition does.
export const VersionSelect = (props: Props) => {
  const { definitionType, project, name, value, onChange, disabled } = props;
  const [revisions, setRevisions] = useState<DefinitionRevision[]>([]);

  useEffect(() => {
    if (!name) {
      setRevisions([]);
      return;
    }
    listDefinitionRevisions({ project, name, type: definitionType }).then((res: any) => {
      setRevisions(res?.revisions || []);
    });
  }, [project, name, definitionType]);

  // A crate's line is its contract, so its types follow the line's latest.
  const line = crateLineOf(name);
  const newest = revisions[0];
  const dates: Record<string, string> = {};
  revisions.forEach((r) => (dates[r.version] = momentDate(r.createTime)));
  const option = (r: DefinitionRevision) => ({ value: r.version, label: versionLabel(r) });
  const named = revisions.filter(isNamed).map(option);
  const numbered = revisions.filter((r) => !isNamed(r)).map(option);
  // Sections: following the latest, then named versions, then bare revisions.
  const options = [
    { label: i18n.t('Latest').toString(), children: [{ value: latest, label: latestLabel(newest) }] },
    ...(named.length > 0 ? [{ label: i18n.t('Versions').toString(), children: named }] : []),
    ...(numbered.length > 0 ? [{ label: i18n.t('Revisions').toString(), children: numbered }] : []),
  ];
  return (
    <div className="version-select">
      <Select
        value={value || latest}
        dataSource={options}
        showSearch
        itemRender={(item: any) => (
          <span className="version-option">
            <span>{item.label}</span>
            {dates[item.value] && <span className="version-option-date">{dates[item.value]}</span>}
          </span>
        )}
        disabled={disabled || !name}
        locale={locale().Select}
        onChange={(v: string) => onChange(v || undefined)}
        aria-label={i18n.t('Version').toString()}
      />
      {name && !value && !line && (
        <div className="version-select-hint">
          <Translation>
            Pinning a version is recommended, so changes to the definition reach this only when you choose.
          </Translation>
        </div>
      )}
      {line && !value && (
        <div className="version-select-hint version-select-note">
          {i18n.t("Follows the latest of its {{line}} line, whose changes keep to that line's contract.", { line })}
        </div>
      )}
    </div>
  );
};
