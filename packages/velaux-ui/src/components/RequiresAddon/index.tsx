import { Link } from 'dva/router';
import React from 'react';
import { AiOutlineAppstoreAdd } from 'react-icons/ai';

import i18n from '../../i18n';
import './index.less';

// requiresAddonReason says why a field or definition is disabled.
export function requiresAddonReason(addon: string): string {
  return i18n.t('Enable the {{addon}} addon to use this', { addon }).toString();
}

// RequiresAddonNote is the reason a field is disabled, linking to the addon
// that enables it.
export const RequiresAddonNote = ({ addon }: { addon: string }) => (
  <Link className="requires-addon-note" to={`/addons/${addon}`} onClick={(e) => e.stopPropagation()}>
    <AiOutlineAppstoreAdd />
    {requiresAddonReason(addon)}
  </Link>
);

// pickerAddons are what a definition picker needs to offer a type whose addon
// is not enabled disabled, saying why.
export const pickerAddons = (enabled?: string[]) => ({ enabled, reason: requiresAddonReason });
