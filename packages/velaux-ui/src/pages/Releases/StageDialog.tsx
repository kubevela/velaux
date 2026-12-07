import { Button, Dialog, Input, Message } from '@alifd/next';
import * as yaml from 'js-yaml';
import React, { useState } from 'react';

import type { Release } from '@velaux/data';
import { stageRelease } from '../../api/release';
import { Translation } from '../../components/Translation';
import { locale } from '../../utils/locale';

type Props = {
  onClose: () => void;
  onStaged: (r: Release) => void;
};

// StageDialog takes a definition, pasted or from a file, and stages it.
export const StageDialog = ({ onClose, onStaged }: Props) => {
  const [text, setText] = useState('');
  const [busy, setBusy] = useState(false);

  const stage = () => {
    let object: unknown;
    try {
      object = yaml.load(text);
    } catch (e) {
      Message.error(`That is not YAML: ${(e as Error).message}`);
      return;
    }
    if (!object || typeof object !== 'object' || Array.isArray(object)) {
      Message.error('Give one definition, as kubectl would apply it.');
      return;
    }
    setBusy(true);
    stageRelease({ object: object as Record<string, unknown> })
      .then((res) => res && onStaged(res))
      .finally(() => setBusy(false));
  };

  const readFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file) {
      file.text().then(setText);
    }
  };

  return (
    <Dialog
      v2
      visible
      width={800}
      title="Stage a rollout"
      onClose={onClose}
      locale={locale().Dialog}
      footer={
        <Button id="stage-release" type="primary" onClick={stage} disabled={busy || !text.trim()}>
          <Translation>Stage</Translation>
        </Button>
      }
    >
      <p className="releases-muted">
        A whole definition, as kubectl would apply it. Staging checks it against every hub on the rollout path and
        applies nothing; CI stages the same way with POST /api/v1/releases.
      </p>
      <input type="file" accept=".yaml,.yml,.json" onChange={readFile} className="stage-file" aria-label="Definition file" />
      <Input.TextArea
        id="stage-text"
        value={text}
        onChange={(v: string) => setText(v)}
        rows={18}
        placeholder={'apiVersion: core.oam.dev/v1beta1\nkind: TraitDefinition\nmetadata:\n  name: ...\nspec:\n  ...'}
        style={{ width: '100%', fontFamily: 'monospace' }}
      />
    </Dialog>
  );
};
