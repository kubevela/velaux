import { Button } from '@alifd/next';
import React from 'react';

import { Translation } from '../Translation';
import './index.less';
import { If } from '../If';
export interface Props {
  title: string;
  // badge sits beside the title, such as a feature's Experimental mark.
  badge?: React.ReactNode;
  subTitle?: string;
  extButtons?: [React.ReactNode];
  addButtonTitle?: string;
  addButtonClick?: () => void;
  buttonSize?: 'small' | 'medium' | 'large';
}

export const ListTitle = function (props: Props) {
  const { title, badge, subTitle, extButtons, addButtonTitle, addButtonClick, buttonSize } = props;

  return (
    <div className="title-wrapper">
      <div>
        <span className="title font-size-20">
          <Translation>{title}</Translation>
          {badge}
        </span>

        {subTitle && (
          <span className="subTitle font-size-14">
            <Translation>{subTitle}</Translation>
          </span>
        )}
      </div>

      <div className="float-right">
        {extButtons &&
          extButtons.map((item) => {
            return item;
          })}
        <If condition={addButtonTitle}>
          <Button size={buttonSize ? buttonSize : 'medium'} type="primary" onClick={addButtonClick}>
            <Translation>{addButtonTitle ? addButtonTitle : ''}</Translation>
          </Button>
        </If>
      </div>
    </div>
  );
};
