import React from 'react';

import { compactType } from '../../utils/definitionType';
import { splitType } from '../../utils/definitionVersion';
import './index.less';

// TypeLabel is a definition type as a list shows it: its name, and the version
// it is pinned to as a badge; a type that follows the latest has none. A
// compact label names a crate's type by its own name.
export const TypeLabel = (props: { type?: string; className?: string; compact?: boolean }) => {
  const { name, version } = splitType(props.type);
  return (
    <span className={props.className}>
      {props.compact ? compactType(props.type) : name}
      {version && <span className="type-version">{version}</span>}
    </span>
  );
};
