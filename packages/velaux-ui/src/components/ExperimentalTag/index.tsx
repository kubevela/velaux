import { Balloon } from '@alifd/next';
import React from 'react';
import { AiOutlineExperiment } from 'react-icons/ai';

import { Translation } from '../Translation';
import './index.less';

const hint = 'Switched on in Platform settings, and it may change.';

// ExperimentalTag marks a feature that is experimental: switched on in
// Platform settings, and liable to change. As an icon, it names itself on hover.
export const ExperimentalTag = ({ small, icon }: { small?: boolean; icon?: boolean }) => {
  if (icon) {
    return (
      <Balloon.Tooltip
        align="r"
        trigger={
          <span className="experimental-icon" aria-label="Experimental">
            <AiOutlineExperiment />
          </span>
        }
      >
        <strong>
          <Translation>Experimental</Translation>
        </strong>
        <div>
          <Translation>{hint}</Translation>
        </div>
      </Balloon.Tooltip>
    );
  }
  return (
    <span className={small ? 'experimental-tag experimental-tag-small' : 'experimental-tag'} title={hint}>
      <Translation>Experimental</Translation>
    </span>
  );
};
