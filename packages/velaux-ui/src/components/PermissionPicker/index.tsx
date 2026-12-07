import { Input, Radio, Select } from '@alifd/next';
import React, { useMemo, useState } from 'react';
import { AiOutlineDown, AiOutlineRight } from 'react-icons/ai';

import type { PermissionAction } from '@velaux/data';
import { locale } from '../../utils/locale';
import { filterTree, groupTree, levelActions, levelOf, levelsFor, resourceTree } from './picker';
import type { Choice, Level, ResourceNode } from './picker';

import './index.less';

type Props = {
  value: Choice;
  onChange: (choice: Choice) => void;
  // known is every resource and action a rule can name.
  known: PermissionAction[];
  // projects is the projects that may be picked.
  projects: string[];
  // everyProject names the choice of no project in particular.
  everyProject: string;
  // projectsHint is said under the projects picked, when some are.
  projectsHint?: string;
};

const levelNames: Record<Level, string> = {
  none: 'None',
  read: 'Read',
  write: 'Write',
  manage: 'Manage',
  custom: 'Custom',
};

// chosenBelow is how many resources under node, itself included, have actions ticked.
const chosenBelow = (node: ResourceNode, choice: Choice): number =>
  (choice.actions[node.path]?.length ? 1 : 0) + node.children.reduce((n, c) => n + chosenBelow(c, choice), 0);

// levelHint says what a level grants on a resource.
const levelHint = (node: ResourceNode, level: Level) =>
  level === 'manage' ? 'every action' : levelActions(node, level).join(', ');

type LevelProps = { node: ResourceNode; actions: string[]; withNone: boolean; onChange: (actions: string[]) => void };

/** LevelPicker grants a resource a level, or custom actions as chips. */
const LevelPicker = ({ node, actions, withNone, onChange }: LevelProps) => {
  const level = levelOf(node, actions);
  const [custom, setCustom] = useState(level === 'custom');
  const shown: Level = custom ? 'custom' : level;
  const levels: Level[] = [...(withNone ? (['none'] as Level[]) : []), ...levelsFor(node), 'custom'];
  return (
    <div className="permission-picker-level">
      <Select
        locale={locale().Select}
        value={shown}
        style={{ width: 130 }}
        dataSource={levels.map((l) => ({ value: l, label: levelNames[l] }))}
        itemRender={(item: { value?: unknown; label?: React.ReactNode }) => (
          <span>
            {item.label}
            {item.value !== 'none' && item.value !== 'custom' && (
              <span className="permission-picker-level-hint"> {levelHint(node, item.value as Level)}</span>
            )}
          </span>
        )}
        onChange={(l: Level) => {
          setCustom(l === 'custom');
          if (l === 'custom') {
            onChange(actions.includes('*') ? node.actions : actions);
          } else {
            onChange(l === 'none' ? [] : levelActions(node, l));
          }
        }}
      />
      {shown === 'custom' && (
        <Select
          locale={locale().Select}
          mode="multiple"
          value={actions}
          dataSource={node.actions}
          onChange={(a: string[]) => onChange(a)}
          placeholder="Actions"
          style={{ flex: 1, minWidth: 180 }}
        />
      )}
    </div>
  );
};

/** PermissionPicker picks permissions on resources, a level each, and the projects they apply in. */
export const PermissionPicker = (props: Props) => {
  const { value, onChange } = props;
  const tree = useMemo(() => resourceTree(props.known), [props.known]);
  const named = value.projects.length > 0;
  const setActions = (path: string, actions: string[]) =>
    onChange({ ...value, actions: { ...value.actions, [path]: actions } });

  const projectsRow = tree.some((n) => n.path.startsWith('project:')) && (
    <div>
      <div className="permission-picker-projects">
        <span>Projects</span>
        <Radio.Group
          value={named ? 'these' : 'every'}
          onChange={(v) => onChange({ ...value, projects: v === 'every' ? [] : props.projects.slice(0, 1) })}
          dataSource={[
            { value: 'every', label: props.everyProject },
            { value: 'these', label: 'These projects', disabled: props.projects.length === 0 },
          ]}
        />
        {named && (
          <Select
            locale={locale().Select}
            mode="multiple"
            showSearch
            value={value.projects}
            dataSource={props.projects}
            onChange={(projects: string[]) => onChange({ ...value, projects })}
            style={{ minWidth: 220 }}
          />
        )}
      </div>
      {named && props.projectsHint && <div className="permission-picker-hint">{props.projectsHint}</div>}
    </div>
  );

  return (
    <div className="permission-picker">
      {projectsRow}
      <TreeLayout tree={tree} value={value} setActions={setActions} />
    </div>
  );
};

type LayoutProps = { tree: ResourceNode[]; value: Choice; setActions: (path: string, actions: string[]) => void };

/** TreeLayout shows every resource, grouped and nested, a level on each. */
const TreeLayout = ({ tree, value, setActions }: LayoutProps) => {
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const [filter, setFilter] = useState('');
  const filtering = filter.trim() !== '';
  const shown = useMemo(() => groupTree(filterTree(tree, filter)), [tree, filter]);
  const row = (node: ResourceNode, depth: number): React.ReactNode => {
    const below = node.children.reduce((n, c) => n + chosenBelow(c, value), 0);
    const isOpen = filtering || (open[node.path] ?? below > 0);
    return (
      <React.Fragment key={node.path}>
        <div className="permission-picker-row" style={{ paddingLeft: depth * 20 }}>
          <div
            className="permission-picker-name"
            onClick={() => node.children.length && setOpen({ ...open, [node.path]: !isOpen })}
          >
            <span className="permission-picker-toggle">
              {node.children.length > 0 && (isOpen ? <AiOutlineDown /> : <AiOutlineRight />)}
            </span>
            <span>{node.label}</span>
            {!isOpen && below > 0 && <span className="permission-picker-count">+{below} below</span>}
          </div>
          <LevelPicker
            node={node}
            actions={value.actions[node.path] || []}
            withNone
            onChange={(a) => setActions(node.path, a)}
          />
        </div>
        {isOpen && node.children.map((c) => row(c, depth + 1))}
      </React.Fragment>
    );
  };
  return (
    <div>
      <Input
        className="permission-picker-filter"
        hasClear
        value={filter}
        onChange={(v: string) => setFilter(v)}
        placeholder="Filter, such as workflows or clusters"
      />
      {shown.map((g) => (
        <div key={g.name}>
          <div className="permission-picker-group-name">{g.name}</div>
          {g.nodes.map((n) => row(n, 0))}
        </div>
      ))}
      {filtering && shown.length === 0 && <div className="permission-picker-hint">Nothing called that.</div>}
    </div>
  );
};
