import React, { Fragment } from 'react';
import { Link } from 'dva/router';

import i18n from '../../i18n';
import type { RedirectShown } from '../../utils/redirects';
import { redirectLink, redirectTargetName } from '../../utils/redirects';
import './index.less';

type Props = {
  // kind is the kind of definition the type names, such as TraitDefinition.
  kind: string;
  // type is the type as the Application writes it.
  type: string;
  redirects: RedirectShown[];
  project: string;
  // onUse renames the type to the definition it is redirected to; unset, the
  // tag offers no Use.
  onUse?: (to: string) => void;
};

// RedirectTag says where KubeVela redirected a type no definition is named
// for: to the definition replacing it, linked to its page, and in which envs
// where they differ. A redirect the Application's user is denied is an error,
// as the type then does not render.
export const RedirectTag = (props: Props) => {
  const { kind, type, redirects, project, onUse } = props;
  if (redirects.length === 0) {
    return null;
  }
  return (
    <span className="redirect-tags">
      {redirects.map((r) => {
        const where = r.envs ? ' ' + i18n.t('in {{envs}}', { envs: r.envs.join(', ') }) : '';
        const title = r.denied
          ? i18n.t(
              'No definition is named {{type}}, so KubeVela redirects it to {{to}}; the application may not use {{to}}, so it does not deploy.',
              { type, to: r.redirectedTo }
            )
          : i18n.t('No definition is named {{type}}, so KubeVela redirects it to {{to}}.', {
              type,
              to: r.redirectedTo,
            });
        return (
          <Fragment key={r.redirectedTo + r.denied + (r.envs || []).join()}>
            <Link
              className={`redirect-tag${r.denied ? ' denied' : ''}`}
              to={redirectLink(kind, r.redirectedTo, project)}
              title={title.toString()}
              onClick={(e: React.MouseEvent) => e.stopPropagation()}
            >
              {i18n.t('redirected to {{to}}', { to: redirectTargetName(type, r.redirectedTo) })}
              {r.denied && ' ' + i18n.t('(not permitted)')}
              {where}
            </Link>
            {onUse && !r.denied && (
              <button
                type="button"
                className="redirect-use"
                title={i18n
                  .t(
                    'Name {{to}} in the application in place of {{type}}, keeping its properties. Deploy to roll it out.',
                    {
                      to: r.redirectedTo,
                      type,
                    }
                  )
                  .toString()}
                onClick={(e: React.MouseEvent) => {
                  e.stopPropagation();
                  onUse(r.redirectedTo);
                }}
              >
                {i18n.t('Use {{to}}', { to: redirectTargetName(type, r.redirectedTo) })}
              </button>
            )}
          </Fragment>
        );
      })}
    </span>
  );
};
