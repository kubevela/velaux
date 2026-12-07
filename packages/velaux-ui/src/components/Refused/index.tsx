import { Button } from '@alifd/next';
import React, { useEffect, useState } from 'react';

import { rootGet } from '../../api/request';
import { hubBase, hubName } from '../../utils/hubBase';
import type { PageRefusal } from '../../utils/pageRefusal';
import { Translation } from '../Translation';

import { Harbour } from './Harbour';
import './index.less';

// Refused stands in for a page refused as a whole: a port turning the user's
// ship away, under the hub's name, with the way back to the Global Portal's
// hubs where the hub was opened through one. What the hub requires is never
// shown, since it would tell an outsider how to get in.
export const Refused = (props: { refusal: PageRefusal }) => {
  const { refusal } = props;
  const throughPortal = hubBase() !== '';
  // The sign is blank until the hub's display name arrives; a hub with none shows its name.
  const [name, setName] = useState(throughPortal ? '' : 'Harbour');
  useEffect(() => {
    if (!throughPortal) {
      return;
    }
    // The portal's own record of the hub is readable whatever the hub thinks of the user.
    rootGet(`/api/v1/hubs/${encodeURIComponent(hubName())}`)
      .then((hub: { alias?: string; name?: string } | undefined) => hub && setName(hub.alias || hub.name || hubName()))
      .catch(() => undefined);
  }, [throughPortal]);
  return (
    <div className="refused">
      <Harbour name={name} />
      <h1>
        <Translation>Forbidden</Translation>
      </h1>
      {refusal.kind === 'page' && (
        <div className="refused-detail">
          <Translation>You may not open this page here:</Translation> <Translation>{refusal.label}</Translation>
        </div>
      )}
      {throughPortal && (
        <Button type="primary" onClick={() => window.location.assign('/')}>
          <Translation>Pick another hub</Translation>
        </Button>
      )}
    </div>
  );
};
