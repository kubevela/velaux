import React from 'react';

import { hubBase } from '../../utils/hubBase';
import type { PageMode } from '../../utils/hubBase';
import Empty from '../Empty';
import { Translation } from '../Translation';

// WrongMode stands in for a page opened where it does not belong: a hub's
// page at the Global Portal's root, or the portal's page on a hub, with a
// link back to the portal where the hub was opened through one.
export const WrongMode = (props: { mode: PageMode; path: string }) => {
  if (props.mode === 'hubs-only') {
    return (
      <Empty
        message={
          <span>
            <Translation>
              This page belongs to a hub, not the Global Portal. Pick a hub above to open it there.
            </Translation>
          </span>
        }
      />
    );
  }
  if (hubBase() !== '') {
    return (
      <Empty
        message={
          <span>
            <Translation>This page is on the Global Portal, not a hub.</Translation>{' '}
            <a href={props.path}>
              <Translation>Open it there</Translation>
            </a>
          </span>
        }
      />
    );
  }
  return <Empty message={<Translation>This page is only on a Global Portal, and this VelaUX is a hub.</Translation>} />;
};
