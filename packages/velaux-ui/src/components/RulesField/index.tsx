import { Button } from '@alifd/next';
import React, { useEffect, useState } from 'react';

import type { PermissionAction } from '@velaux/data';
import { PermissionPicker } from '../PermissionPicker';
import { pickerRules, readChoice } from '../PermissionPicker/picker';
import { RuleEditor } from '../RuleEditor';
import { fromDrafts, toDraft } from '../RuleEditor/rules';
import type { DraftRule } from '../RuleEditor/rules';

type Props = {
  rules: DraftRule[];
  onChange: (rules: DraftRule[]) => void;
  // known is every resource and action a rule can name.
  known: PermissionAction[];
  projects: string[];
  // everyProject names the choice of no project in particular.
  everyProject: string;
  projectsHint?: string;
  // atLeastOne keeps the typed editor's last rule from being removed.
  atLeastOne?: boolean;
};

/** RulesField edits permission rules with the picker, or as typed rules for what the picker cannot show. */
export const RulesField = (props: Props) => {
  const choice = readChoice(fromDrafts(props.rules), props.known);
  const [typed, setTyped] = useState<boolean | undefined>(undefined);
  useEffect(() => {
    if (typed === undefined && props.known.length > 0) {
      setTyped(!choice);
    }
  }, [props.known, typed, choice]);
  if (typed === undefined) {
    return null;
  }
  return (
    <div>
      {typed ? (
        <RuleEditor rules={props.rules} actions={props.known} onChange={props.onChange} atLeastOne={props.atLeastOne} />
      ) : (
        <PermissionPicker
          value={choice || { actions: {}, projects: [] }}
          onChange={(next) => props.onChange(pickerRules(next).map(toDraft))}
          known={props.known}
          projects={props.projects}
          everyProject={props.everyProject}
          projectsHint={props.projectsHint}
        />
      )}
      <Button text type="primary" disabled={typed && !choice} onClick={() => setTyped(!typed)} style={{ marginTop: 8 }}>
        {typed ? (choice ? 'Use the picker' : 'These rules go beyond the picker') : 'Edit as rules'}
      </Button>
    </div>
  );
};
