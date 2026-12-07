import { Button, Message } from '@alifd/next';
import React from 'react';
import CopyToClipboard from 'react-copy-to-clipboard';
import { AiOutlineCopy } from 'react-icons/ai';

import { Translation } from '../../../../components/Translation';
import './index.less';

// CreatedSecret shows a SCIM secret just made, the one time it can be shown.
export const CreatedSecret = (props: { secret: string }) => (
  <>
    <p>
      <Translation>
        This is the only time the secret is shown. Only a hash of it is kept, so if it is lost, revoke it and make
        another.
      </Translation>
    </p>
    <div className="scim-secret">
      <code>{props.secret}</code>
      <CopyToClipboard text={props.secret} onCopy={() => Message.success('Copied')}>
        <Button text type="primary">
          <AiOutlineCopy /> <Translation>Copy</Translation>
        </Button>
      </CopyToClipboard>
    </div>
  </>
);
