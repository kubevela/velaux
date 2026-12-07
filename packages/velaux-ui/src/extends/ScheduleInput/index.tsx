import { Input } from '@alifd/next';
import React from 'react';

import { describeCron, describeDuration } from '../../utils/schedule';

type Props = {
  id?: string;
  value?: any;
  onChange?: (value: any) => void;
  disabled?: boolean;
  placeholder?: string;
  kind: 'duration' | 'cron';
};

// ScheduleInput is a duration or a cron schedule typed as text, read back in
// words under the input while it is valid.
const ScheduleInput = (props: Props) => {
  const { id, value, onChange, disabled, placeholder, kind } = props;
  const text = value === undefined || value === null ? '' : String(value);
  const words = text ? (kind === 'cron' ? describeCron(text) : describeDuration(text)) : undefined;
  return (
    <div style={{ width: '100%' }}>
      <Input
        id={id}
        disabled={disabled}
        autoComplete="off"
        placeholder={placeholder}
        value={text}
        style={{ width: '100%' }}
        onChange={(v: string) => onChange?.(v === '' ? undefined : v)}
      />
      {words && <div className="ui-schema-preview">{words}</div>}
    </div>
  );
};

export default ScheduleInput;
