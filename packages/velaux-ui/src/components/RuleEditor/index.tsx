import { Button, Input, Select } from '@alifd/next';
import React from 'react';
import { AiOutlineDelete, AiOutlinePlus } from 'react-icons/ai';

import type { PermissionAction } from '@velaux/data';
import { locale } from '../../utils/locale';
import { Translation } from '../Translation';
import { actionsFor, blankRule, fromDraft } from './rules';
import type { DraftRule } from './rules';

import './index.less';

type Props = {
  rules: DraftRule[];
  // actions is every resource and action a rule can name, for the action picker.
  actions: PermissionAction[];
  onChange: (rules: DraftRule[]) => void;
  // atLeastOne keeps the last rule from being removed.
  atLeastOne?: boolean;
  // actionsWidth is how wide the action picker is.
  actionsWidth?: number;
};

/** RuleEditor edits permission rules: an effect, resources as typed, and actions. */
export const RuleEditor = (props: Props) => {
  const { rules, actions, onChange } = props;
  const set = (i: number, change: Partial<DraftRule>) =>
    onChange(rules.map((r, j) => (j === i ? { ...r, ...change } : r)));
  return (
    <div>
      {rules.map((r, i) => (
        <div className="rule-editor-row" key={i}>
          <Select
            locale={locale().Select}
            value={r.effect}
            dataSource={['Allow', 'Deny']}
            onChange={(effect) => set(i, { effect })}
            style={{ width: 96 }}
          />
          <Input value={r.resources} onChange={(resources) => set(i, { resources })} style={{ flex: 1 }} />
          <Select
            locale={locale().Select}
            mode="tag"
            value={r.actions}
            dataSource={actionsFor(fromDraft(r).resources[0] || '', actions)}
            onChange={(v) => set(i, { actions: v as string[] })}
            style={{ width: props.actionsWidth || 280 }}
          />
          <Button
            text
            disabled={props.atLeastOne && rules.length === 1}
            onClick={() => onChange(rules.filter((_, j) => j !== i))}
          >
            <AiOutlineDelete />
          </Button>
        </div>
      ))}
      <Button text type="primary" onClick={() => onChange([...rules, blankRule()])}>
        <AiOutlinePlus /> <Translation>Add rule</Translation>
      </Button>
    </div>
  );
};
