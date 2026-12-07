import { Message } from '@alifd/next';
import React from 'react';

import i18n from '../../i18n';
import { redirectedForm } from '../../utils/redirects';

// RedirectedNotice says, above a form, that the type written is redirected
// and the form is the replacing definition's, which KubeVela renders it with.
export const RedirectedNotice = (props: { detail?: { name: string; type?: string; redirectedFrom?: string } }) => {
  const form = redirectedForm(props.detail);
  if (!form) {
    return null;
  }
  return (
    <Message type="notice" style={{ marginBottom: '12px', width: '100%' }}>
      {i18n.t('Redirected {{from}} → {{to}}', form)}
    </Message>
  );
};
