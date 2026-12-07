import { Dropdown, Menu, Select } from '@alifd/next';
import classNames from 'classnames';
import React from 'react';
import { TbArrowRight, TbArrowsSplit2 } from 'react-icons/tb';
import {
  BsArrowLeftShort,
  BsArrowRepeat,
  BsArrowRightShort,
  BsCollection,
  BsPlus,
  BsPlusLg,
  BsSquare,
  BsTrash3,
  BsXLg,
} from 'react-icons/bs';

import type { WorkflowMode, WorkflowStep, WorkflowStepBase } from '@velaux/data';

import i18n from '../../i18n';
import { locale } from '../../utils/locale';
import type { RedirectShown } from '../../utils/redirects';
import { RedirectTag } from '../RedirectTag';
import type { StepEdge } from '../PipelineGraph/dependencies';
import { canMove, forwardWaits, stepEdges } from '../PipelineGraph/dependencies';
import { StepEdges, stepWidth, useStepLayout } from '../PipelineGraph/layout';
import { Translation } from '../Translation';
import { describeItems } from '../PipelineGraph/loop';
import { addPreview, canDependOn } from './edit';
import { canAddLoop } from './loop-edit';
import { loopModeLabel } from './loop-items';
import '../PipelineGraph/index.less';

// AddAt is what to add and where: a step, a group or a loop, into a group or
// the top level, after a step (in the middle, or as a branch from it) or last.
export type AddAt = { kind: 'step' | 'group' | 'loop'; group?: string; after?: string; branch?: boolean };

type StudioGraphProps = {
  steps: WorkflowStep[];
  mode: WorkflowMode;
  // subMode is how a group's steps run unless the group names its own.
  subMode: WorkflowMode;
  // group is the step group these steps belong to, if any.
  group?: string;
  onAdd: (at: AddAt) => void;
  onEdit: (step: WorkflowStepBase, group?: string) => void;
  onDelete: (name: string, group?: string) => void;
  // onLoop opens a top-level step's loop: to make it repeat, or to change or
  // stop its repeating.
  onLoop: (step: WorkflowStep) => void;
  // loops is whether the controller runs loops, so steps can be made to repeat.
  loops?: boolean;
  onGroupMode: (group: string, mode: WorkflowMode) => void;
  onMove: (name: string, group: string | undefined, delta: -1 | 1) => void;
  // onLink makes step `to` wait on step `from`; onUnlink stops it.
  onLink: (from: string, to: string, group?: string) => void;
  onUnlink: (from: string, to: string, group?: string) => void;
  // readOnly draws the steps with none of the controls that change them.
  readOnly?: boolean;
  onResize?: () => void;
  // stepRedirects is where KubeVela redirected a step type; project is the
  // project whose definitions the redirect links to.
  stepRedirects?: (type: string) => RedirectShown[];
  project?: string;
  // onUseStepType renames the steps of a redirected type to the definition replacing it.
  onUseStepType?: (from: string, to: string) => void;
};

// Drag is a line being drawn from a step's port to the pointer, in the graph's
// own coordinates.
type Drag = { from: string; x0: number; y0: number; x: number; y: number };

const modeOptions = () => [
  { value: 'StepByStep', label: i18n.t('In order').toString() },
  { value: 'DAG', label: i18n.t('In parallel').toString() },
];

const label = (step: { alias?: string; name: string }) => step.alias || step.name;

// StepTools are a card's moves (where steps run in order, each offered only
// where it keeps the step after what it waits on), Repeat (for a top-level step
// that is not yet a loop) and Delete, shown on hover.
const StepTools = (props: {
  onDelete: () => void;
  onRepeat?: () => void;
  onMove?: (delta: -1 | 1) => void;
  earlier?: boolean;
  later?: boolean;
}) => {
  const tool = (title: string, icon: React.ReactNode, onClick: () => void, disabled?: boolean) => (
    <button
      type="button"
      className="studio-tool"
      title={i18n.t(title).toString()}
      disabled={disabled}
      onClick={(event) => {
        event.stopPropagation();
        onClick();
      }}
    >
      {icon}
    </button>
  );
  return (
    <span className="studio-step-tools">
      {props.onMove && tool('Move earlier', <BsArrowLeftShort />, () => props.onMove!(-1), !props.earlier)}
      {props.onMove && tool('Move later', <BsArrowRightShort />, () => props.onMove!(1), !props.later)}
      {props.onRepeat && tool('Repeat this once per item', <BsArrowRepeat />, props.onRepeat)}
      {tool('Delete', <BsTrash3 />, props.onDelete)}
    </span>
  );
};

type AddItem = { key: string; label: string; icon: React.ReactNode; disabled?: boolean; note?: string };

// AddMenu opens, on hover, the things that can be added from where it sits,
// beside its trigger and centred on it; clicking the trigger adds a step.
// preview, where given, draws what the hovered item would do beside the list.
const AddMenu = (props: {
  items: AddItem[];
  onPick: (key: string) => void;
  preview?: (key: string) => React.ReactNode;
  children: React.ReactNode;
}) => {
  const first = props.items.find((item) => !item.disabled)?.key || '';
  const [hovered, setHovered] = React.useState(first);
  // open marks the trigger while its menu is showing, so it stays lit.
  const [open, setOpen] = React.useState(false);
  const trigger = React.isValidElement(props.children)
    ? React.cloneElement(props.children as React.ReactElement<{ className?: string }>, {
        className: classNames((props.children as React.ReactElement<{ className?: string }>).props.className, { open }),
      })
    : props.children;
  return (
    <Dropdown
      triggerType="hover"
      delay={250}
      trigger={trigger}
      align="cl cr"
      offset={[12, 0]}
      animation={false}
      onVisibleChange={(visible: boolean) => {
        setOpen(visible);
        if (visible) {
          setHovered(first);
        }
      }}
    >
      <div className="studio-add-menu" onClick={(event: React.MouseEvent) => event.stopPropagation()}>
        <Menu onItemClick={(key: string) => props.onPick(key)}>
          {props.items.map((item) => (
            <Menu.Item key={item.key} disabled={item.disabled} onMouseEnter={() => setHovered(item.key)}>
              <span className="studio-add-icon">{item.icon}</span>
              <Translation>{item.label}</Translation>
              {item.note && (
                <span className="studio-add-note">
                  <Translation>{item.note}</Translation>
                </span>
              )}
            </Menu.Item>
          ))}
        </Menu>
        {props.preview && (
          // Every item's preview is laid out in the same place, the hovered one
          // shown: the menu keeps the size of the largest, so it never moves
          // under the pointer.
          <div className="studio-add-preview">
            {props.items.map((item) => (
              <div key={item.key} className={classNames('pv-layer', { shown: item.key === hovered })}>
                {props.preview!(item.key)}
              </div>
            ))}
          </div>
        )}
      </div>
    </Dropdown>
  );
};

// PreviewTree draws a small tree: root, then each node as a chip, a node's
// children nested under it; added marks the chip that would be new, and a
// group is drawn as a box holding a couple of small steps.
type PreviewNode = { label: string; added?: boolean; group?: boolean; loop?: boolean; children?: PreviewNode[] };
const PreviewTree = (props: { root: string; nodes: PreviewNode[]; caption: string }) => {
  const shown = (nodes: PreviewNode[]) => {
    const limit = 4;
    const extra = nodes.length - limit;
    return (
      <ul className="pv-tree">
        {nodes.slice(0, limit).map((n) => (
          <li key={n.label}>
            {n.loop ? (
              <span className={classNames('pv-chip', 'pv-group', 'pv-loop', { added: n.added })}>
                <span className="pv-group-tag">
                  <BsArrowRepeat />
                  <Translation>Loop</Translation>
                </span>
                <Translation>{n.label}</Translation>
                <span className="pv-subs">
                  <span className="pv-sub" />
                </span>
              </span>
            ) : n.group ? (
              <span className={classNames('pv-chip', 'pv-group', { added: n.added })}>
                <span className="pv-group-tag">
                  <BsCollection />
                  <Translation>Group</Translation>
                </span>
                <Translation>{n.label}</Translation>
                <span className="pv-subs">
                  <span className="pv-sub" />
                  <span className="pv-sub" />
                </span>
              </span>
            ) : (
              <span className={classNames('pv-chip', { added: n.added })}>
                <Translation>{n.label}</Translation>
              </span>
            )}
            {n.children && n.children.length > 0 && shown(n.children)}
          </li>
        ))}
        {extra > 0 && (
          <li>
            <span className="pv-more">+{extra}</span>
          </li>
        )}
      </ul>
    );
  };
  return (
    <div className="pv">
      <span className="pv-chip root">{props.root}</span>
      {shown(props.nodes)}
      <div className="pv-caption">
        <Translation>{props.caption}</Translation>
      </div>
    </div>
  );
};

// LoopStrip heads a loop's card: tagged as a loop, what it repeats over and how
// the items run. Clicking it opens the loop.
const LoopStrip = (props: { step: WorkflowStep; readOnly?: boolean; onOpen: () => void }) => {
  const forEach = props.step.forEach!;
  const items = describeItems(forEach);
  const source =
    items.source === 'from' ? 'from' : items.source === 'expression' ? 'from the expression' : 'for each of';
  return (
    <button
      type="button"
      className="studio-loop-strip"
      title={i18n.t(props.readOnly ? 'What this loop repeats over' : 'Change what this repeats over').toString()}
      disabled={props.readOnly}
      onClick={(event) => {
        event.stopPropagation();
        props.onOpen();
      }}
    >
      <span className="step-group-tag loop-tag">
        <BsArrowRepeat />
        <Translation>Loop</Translation>
      </span>
      <span className="studio-loop-items">
        <Translation>{source}</Translation>
        {items.chips.map((c) => (
          <code key={c} className="studio-loop-chip" title={c}>
            {c}
          </code>
        ))}
        {items.more > 0 && <span className="studio-loop-more">+{items.more}</span>}
      </span>
      {forEach.key && forEach.key.length > 0 && (
        <span className="studio-loop-items">
          <Translation>named by</Translation>
          <code className="studio-loop-chip">{forEach.key.join(' - ')}</code>
        </span>
      )}
      <span className="studio-loop-mode">
        <Translation>{loopModeLabel(forEach.mode)}</Translation>
      </span>
    </button>
  );
};

// StudioGraph draws a workflow's steps for editing, laid out by what they wait
// on as a run is. Each card adds after it inline or as a branch; clicking a
// card edits it, and hovering a card shows its moves and Delete. A group holds
// its own steps the same way, in its own mode.
export const StudioGraph = (props: StudioGraphProps) => {
  const {
    steps,
    mode,
    subMode,
    group,
    onAdd,
    onEdit,
    onDelete,
    onLoop,
    loops = true,
    onGroupMode,
    onMove,
    onLink,
    onUnlink,
    readOnly,
    stepRedirects,
    project,
    onUseStepType,
    onResize,
  } = props;
  // Lines are drawn and removed by hand only where steps run in parallel: in
  // order, the order is the dependency.
  const linking = mode === 'DAG' && !readOnly;
  const [drag, setDrag] = React.useState<Drag>();
  const [picked, setPicked] = React.useState<StepEdge>();
  const [, setNestedResizes] = React.useState(0);
  const nestedResized = React.useCallback(() => setNestedResizes((n) => n + 1), []);
  const edges = stepEdges(steps, steps, mode);
  // In order, a step waiting on a later one would wait for ever.
  const forward = mode === 'StepByStep' ? forwardWaits(steps) : [];
  const isForward = (from: string, to: string) => forward.some((f) => f.step === to && f.waitsOn === from);
  const tools = (step: WorkflowStep, index: number) =>
    readOnly ? null : (
      <StepTools
        onDelete={() => onDelete(step.name, group)}
        onRepeat={canAddLoop(group, loops) && !step.forEach ? () => onLoop(step) : undefined}
        onMove={mode === 'StepByStep' ? (delta) => onMove(step.name, group, delta) : undefined}
        earlier={canMove(steps, index, -1)}
        later={canMove(steps, index, 1)}
      />
    );
  // addItems are what can be added: no group or loop inside a group, since
  // only a top-level step can repeat, and no loop where the controller runs
  // none.
  const addItems: AddItem[] = [
    { key: 'step', label: 'Step', icon: <BsSquare /> },
    { key: 'group', label: 'Group', icon: <BsCollection />, disabled: !!group },
    ...(loops ? [{ key: 'loop', label: 'Loop', icon: <BsArrowRepeat />, disabled: !canAddLoop(group, loops) }] : []),
  ];
  const kindOf = (key: string): AddAt['kind'] => (key === 'group' ? 'group' : key === 'loop' ? 'loop' : 'step');
  const labelOf = (name: string) => label(steps.find((x) => x.name === name) || { name });
  // previewAfter draws what adding the hovered item after step would do,
  // inline or as a branch.
  const previewAfter = (step: WorkflowStep, key: string, branch: boolean) => {
    const { moved, stay } = addPreview(steps, step.name, branch ? 'branch' : 'step', mode);
    const added: PreviewNode = {
      label: key === 'group' ? 'New group' : key === 'loop' ? 'New loop' : 'New step',
      added: true,
      group: key === 'group',
      loop: key === 'loop',
      children: moved.map((n) => ({ label: labelOf(n) })),
    };
    const kept = stay.map((n) => ({ label: labelOf(n) }));
    return (
      <PreviewTree
        root={label(step)}
        nodes={branch ? [...kept, added] : [added, ...kept]}
        caption={
          branch
            ? 'Runs alongside, nothing waits on it'
            : moved.length > 0
            ? 'Runs before what followed'
            : 'Runs after this step'
        }
      />
    );
  };
  // addPair is a card's two ways to add after it, joined by a +: inline, in
  // the middle of what follows, and as a branch beside it (in parallel only).
  // Clicking one adds a step that way; hovering offers a step, group or loop.
  const addPair = (step: WorkflowStep) => {
    const half = (branch: boolean) => {
      const off = branch && mode !== 'DAG';
      const button = (
        <button
          type="button"
          className={classNames('studio-add-half', branch ? 'branch' : 'inline')}
          disabled={off}
          title={i18n
            .t(off ? 'Branches need steps to run in parallel' : branch ? 'Add a branch' : 'Add inline')
            .toString()}
          onClick={(event) => {
            event.stopPropagation();
            onAdd({ kind: 'step', group, after: step.name, branch });
          }}
        >
          {branch ? <TbArrowsSplit2 strokeWidth={2.5} /> : <TbArrowRight strokeWidth={2.5} />}
        </button>
      );
      return off ? (
        button
      ) : (
        <AddMenu
          preview={(key) => previewAfter(step, key, branch)}
          items={addItems}
          onPick={(key) => onAdd({ kind: kindOf(key), group, after: step.name, branch })}
        >
          {button}
        </AddMenu>
      );
    };
    return (
      <span className="studio-add-pair" onClick={(event) => event.stopPropagation()}>
        {half(false)}
        <span className="studio-add-join">
          <BsPlus />
        </span>
        {half(true)}
      </span>
    );
  };
  const layout = useStepLayout(
    steps.map((s) => s.name),
    edges,
    onResize
  );

  // local turns a pointer position into the graph's own coordinates.
  const local = (clientX: number, clientY: number) => {
    const r = layout.container.current?.getBoundingClientRect();
    return { x: clientX - (r?.left || 0), y: clientY - (r?.top || 0) };
  };
  const startDrag = (from: string) => (event: React.MouseEvent) => {
    event.stopPropagation();
    event.preventDefault();
    const b = layout.box(from);
    const p = local(event.clientX, event.clientY);
    setPicked(undefined);
    setDrag({ from, x0: b.left + b.width, y0: b.top + b.height / 2, x: p.x, y: p.y });
  };
  React.useEffect(() => {
    if (!drag) {
      return;
    }
    const move = (event: MouseEvent) => {
      const p = local(event.clientX, event.clientY);
      setDrag((d) => (d ? { ...d, x: p.x, y: p.y } : d));
    };
    const drop = (event: MouseEvent) => {
      // Only a card of this graph, not one inside a group or outside it.
      const target = (document.elementFromPoint(event.clientX, event.clientY) as HTMLElement | null)?.closest(
        '.workflow-step'
      ) as HTMLElement | null;
      const to = target && target.parentElement === layout.container.current ? target.dataset.stepKey : undefined;
      if (to && canDependOn(steps, drag.from, to)) {
        onLink(drag.from, to, group);
      }
      setDrag(undefined);
    };
    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', drop);
    return () => {
      window.removeEventListener('mousemove', move);
      window.removeEventListener('mouseup', drop);
    };
    // The listeners follow one drag; they are replaced when it starts or ends.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [drag?.from]);
  const removable = (e: StepEdge) => !!steps.find((s) => s.name === e.to)?.dependsOn?.includes(e.from);
  const pickedAt = picked && layout.middle(picked);

  return (
    <div className="studio-graph" onClick={() => setPicked(undefined)}>
      <div ref={layout.container} className={classNames('run-graph', { dragging: !!drag })} style={layout.size}>
        <StepEdges
          layout={layout}
          edges={edges}
          className={(e) =>
            classNames('workflow-connector', isForward(e.from, e.to) ? 'forward' : 'reached', {
              picked: picked && picked.from === e.from && picked.to === e.to,
            })
          }
          front={(e) => isForward(e.from, e.to)}
          onPick={linking ? (e) => setPicked(e) : undefined}
          title={(e) =>
            removable(e)
              ? i18n.t('Click to select, then remove').toString()
              : i18n.t("This step reads the other one's outputs; change its Inputs to remove this").toString()
          }
        />
        {drag && (
          <svg
            className="workflow-connectors front studio-drag-line"
            width={layout.size.width}
            height={layout.size.height}
          >
            <path d={`M ${drag.x0} ${drag.y0} L ${drag.x} ${drag.y}`} />
          </svg>
        )}
        {picked && pickedAt && removable(picked) && (
          <button
            type="button"
            className="studio-unlink"
            style={{ left: pickedAt.x - 10, top: pickedAt.y - 10 }}
            title={i18n.t('Remove this dependency').toString()}
            onClick={(event) => {
              event.stopPropagation();
              onUnlink(picked.from, picked.to, group);
              setPicked(undefined);
            }}
          >
            <BsXLg />
          </button>
        )}
        {steps.map((step, index) => {
          const isGroup = step.type === 'step-group';
          const looped = !!step.forEach;
          const ownMode: WorkflowMode = (step.mode as WorkflowMode) || subMode;
          return (
            <div
              key={step.name}
              className={classNames('workflow-step', {
                'drop-ok': drag && drag.from !== step.name && canDependOn(steps, drag.from, step.name),
                'drop-no': drag && drag.from !== step.name && !canDependOn(steps, drag.from, step.name),
              })}
              data-step-key={step.name}
              style={layout.place(step.name)}
            >
              <div
                className={classNames('step', 'studio-step', { group: isGroup, open: isGroup, looped })}
                style={isGroup ? undefined : { width: stepWidth }}
                onClick={(event) => {
                  event.stopPropagation();
                  if (!readOnly) {
                    onEdit(step, group);
                  }
                }}
              >
                {looped && step.forEach && <LoopStrip step={step} readOnly={readOnly} onOpen={() => onLoop(step)} />}
                {isGroup && (
                  <div className="step-group-head">
                    <span className="step-group-tag">
                      <BsCollection />
                      <Translation>Group</Translation>
                    </span>
                    {tools(step, index)}
                  </div>
                )}
                <div className="studio-step-head">
                  <div className="step-name" title={label(step)}>
                    {label(step)}
                  </div>
                  {!isGroup && tools(step, index)}
                </div>
                <div className="step-meta">
                  {isGroup ? (
                    <>
                      <span className="step-type">
                        {step.subSteps?.length || 0}{' '}
                        <Translation>{step.subSteps?.length === 1 ? 'step' : 'steps'}</Translation>
                      </span>
                      <span className="studio-group-mode" onClick={(event) => event.stopPropagation()}>
                        <Select
                          size="small"
                          locale={locale().Select}
                          value={ownMode}
                          dataSource={modeOptions()}
                          title={i18n.t('How the steps in this group run').toString()}
                          disabled={readOnly}
                          onChange={(value: WorkflowMode) => onGroupMode(step.name, value)}
                        />
                      </span>
                    </>
                  ) : (
                    <span className="step-type">
                      {step.type}
                      {stepRedirects && (
                        <RedirectTag
                          kind="WorkflowStepDefinition"
                          type={step.type}
                          redirects={stepRedirects(step.type)}
                          project={project || ''}
                          onUse={readOnly || !onUseStepType ? undefined : (to: string) => onUseStepType(step.type, to)}
                        />
                      )}
                    </span>
                  )}
                </div>
                {forward
                  .filter((f) => f.step === step.name)
                  .map((f) => (
                    <div key={f.waitsOn} className="studio-warning">
                      {i18n.t('Waits on').toString()}{' '}
                      {label(steps.find((x) => x.name === f.waitsOn) || { name: f.waitsOn })},{' '}
                      {i18n.t('which runs after it, so this run would never finish').toString()}
                    </div>
                  ))}
                {!isGroup && step.description && (
                  <div className="step-caption" title={step.description}>
                    {step.description}
                  </div>
                )}
                {isGroup && (
                  <div className="step-group-body" onClick={(event) => event.stopPropagation()}>
                    <StudioGraph
                      steps={(step.subSteps || []) as WorkflowStep[]}
                      mode={ownMode}
                      subMode={subMode}
                      group={step.name}
                      onAdd={onAdd}
                      onEdit={onEdit}
                      onDelete={onDelete}
                      onLoop={onLoop}
                      loops={loops}
                      onGroupMode={onGroupMode}
                      onMove={onMove}
                      onLink={onLink}
                      onUnlink={onUnlink}
                      readOnly={readOnly}
                      onResize={nestedResized}
                      stepRedirects={stepRedirects}
                      project={project}
                      onUseStepType={onUseStepType}
                    />
                  </div>
                )}
              </div>
              {!readOnly && addPair(step)}
              {linking && (
                <span
                  className="studio-port"
                  title={i18n.t('Drag onto a step that should wait on this one').toString()}
                  onMouseDown={startDrag(step.name)}
                />
              )}
            </div>
          );
        })}
      </div>
      {!readOnly && (
        <AddMenu
          items={addItems.filter((item) => item.key !== 'branch')}
          onPick={(key) => onAdd({ kind: kindOf(key), group })}
        >
          <button
            type="button"
            className="studio-add-step"
            onClick={(event) => {
              event.stopPropagation();
              onAdd({ kind: 'step', group });
            }}
          >
            <BsPlusLg />
            <Translation>{group ? 'Add to this group' : 'Add'}</Translation>
          </button>
        </AddMenu>
      )}
    </div>
  );
};
