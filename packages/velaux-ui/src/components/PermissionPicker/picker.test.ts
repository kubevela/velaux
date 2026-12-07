import 'mocha';
import { assert } from 'chai';

import {
  filterTree,
  groupTree,
  labelOf,
  levelActions,
  levelOf,
  levelsFor,
  mergeKnown,
  pickerRules,
  readChoice,
  resourceTree,
} from './picker';

const known = [
  { resource: 'project:{projectName}', actions: ['detail', 'list'] },
  {
    resource: 'project:{projectName}/application:{appName}',
    actions: ['detail', 'list', 'update'],
    implies: { detail: ['health', 'status'] },
  },
  { resource: 'project:{projectName}/application:{appName}/workflow:{workflowName}', actions: ['restart'] },
  {
    resource: 'project:{projectName}/application:{appName}/workflow:{workflowName}/record:{record}',
    actions: ['terminate'],
  },
  { resource: 'cluster:{clusterName}', actions: ['list'] },
  { resource: 'cluster:{clusterName}/namespace:*', actions: ['create'] },
  { resource: 'project:{projectName}/pipeline:{pipelineName}/pipelineRun:{runName}', actions: ['stop'] },
];

describe('permission picker', () => {
  it('nests each resource under its parent, by name', () => {
    const tree = resourceTree(known);
    assert.deepEqual(
      tree.map((n) => n.label),
      ['Clusters', 'Projects']
    );
    const projects = tree[1];
    assert.deepEqual(
      projects.children.map((n) => n.label),
      ['Applications', 'Pipeline runs'],
      'a resource whose parent is not listed hangs from the nearest that is'
    );
    assert.equal(projects.children[0].children[0].label, 'Workflows');
    assert.equal(projects.children[0].children[0].children[0].label, 'Runs');
  });

  it('names a resource from its last part', () => {
    assert.equal(labelOf('project:{projectName}/envBinding:{envName}'), 'Environments');
    assert.equal(labelOf('policy:*'), 'Policies');
    assert.equal(labelOf('project:{projectName}/projectUser:{userName}'), 'Members');
  });

  it('writes a rule per resource ticked, in every project or the ones picked', () => {
    const choice = {
      actions: {
        'project:{projectName}/application:{appName}': ['list', 'detail'],
        'cluster:{clusterName}': ['list'],
        'project:{projectName}/application:{appName}/workflow:{workflowName}': [],
      },
      projects: [],
    };
    assert.deepEqual(pickerRules(choice), [
      { resources: ['cluster:*'], actions: ['list'] },
      { resources: ['project:{projectName}/application:*'], actions: ['detail', 'list'] },
    ]);
    assert.deepEqual(pickerRules({ ...choice, projects: ['shop', 'payments'] }), [
      { resources: ['cluster:*'], actions: ['list'] },
      { resources: ['project:payments/application:*', 'project:shop/application:*'], actions: ['detail', 'list'] },
    ]);
  });

  it('reads rules it wrote back into ticks', () => {
    const choice = {
      actions: { 'project:{projectName}/application:{appName}': ['detail', 'list'], 'cluster:{clusterName}': ['*'] },
      projects: ['shop'],
    };
    assert.deepEqual(readChoice(pickerRules(choice), known), choice);
    assert.deepEqual(
      readChoice([{ resources: ['project:*/application:*'], actions: ['list'] }], known),
      {
        actions: { 'project:{projectName}/application:{appName}': ['list'] },
        projects: [],
      },
      'every project, as a key resolves it'
    );
  });

  it('leaves rules the picker cannot show to the typed editor', () => {
    for (const rules of [
      [{ resources: ['cluster:*'], actions: ['list'], effect: 'Deny' }],
      [{ resources: ['project:{projectName}/application:cart'], actions: ['list'] }],
      [{ resources: ['nothing:*'], actions: ['list'] }],
      [
        { resources: ['project:shop/application:*'], actions: ['list'] },
        { resources: ['project:payments/application:*/workflow:*'], actions: ['restart'] },
      ],
      [
        { resources: ['cluster:*'], actions: ['list'] },
        { resources: ['cluster:*'], actions: ['detail'] },
      ],
    ]) {
      assert.isUndefined(readChoice(rules, known), JSON.stringify(rules));
    }
  });
});

describe('permissions across hubs', () => {
  it('takes every resource any hub lists, with every action any lists for it', () => {
    const merged = mergeKnown([
      [
        { resource: 'cluster:{clusterName}', actions: ['list'] },
        { resource: 'project:{projectName}', actions: ['detail'], implies: { detail: ['status'] } },
      ],
      [
        { resource: 'cluster:{clusterName}', actions: ['create', 'list'] },
        { resource: 'definition:{definitionName}', actions: ['list'] },
      ],
    ]);
    assert.deepEqual(merged, [
      { resource: 'cluster:{clusterName}', actions: ['create', 'list'], implies: {} },
      { resource: 'definition:{definitionName}', actions: ['list'], implies: {} },
      { resource: 'project:{projectName}', actions: ['detail'], implies: { detail: ['status'] } },
    ]);
  });
});

describe('permission picker groups and names', () => {
  it('names resources as the UI does', () => {
    assert.equal(labelOf('cloudshell'), 'Cloud Shell');
    assert.equal(labelOf('defkit:*'), 'DefKit');
    assert.equal(labelOf('managePlugin:{pluginName}'), 'Plugins');
    assert.equal(labelOf('project:{projectName}/projectUser:{userName}'), 'Members');
    assert.equal(labelOf('project:{projectName}/application:{appName}/envBinding:{envName}'), 'Environments');
    assert.equal(labelOf('project:{projectName}/query:*'), 'VelaQL queries');
    assert.equal(labelOf('project:{projectName}/application:{appName}/workflow:{w}/record:{r}'), 'Runs');
  });

  it('puts each top-level resource in Delivery, Platform or Access, and the rest in Other', () => {
    const groups = groupTree(
      resourceTree([
        { resource: 'user:{userName}', actions: ['list'] },
        { resource: 'project:{projectName}', actions: ['list'] },
        { resource: 'cluster:{clusterName}', actions: ['list'] },
        { resource: 'serviceKey:*', actions: ['list'] },
        { resource: 'somethingNew:*', actions: ['list'] },
      ])
    );
    assert.deepEqual(
      groups.map((g) => [g.name, g.nodes.map((n) => n.label)]),
      [
        ['Delivery', ['Projects']],
        ['Platform', ['Clusters']],
        ['Access', ['Service keys', 'Users']],
        ['Other', ['Something news']],
      ]
    );
  });

  it('filters to the rows whose name matches, with the rows above them', () => {
    const tree = resourceTree(known);
    const shown = filterTree(tree, 'work');
    assert.deepEqual(
      shown.map((n) => n.label),
      ['Projects']
    );
    assert.deepEqual(
      shown[0].children.map((n) => n.label),
      ['Applications']
    );
    assert.deepEqual(
      shown[0].children[0].children.map((n) => n.label),
      ['Workflows']
    );
    assert.deepEqual(
      shown[0].children[0].children[0].children.map((n) => n.label),
      ['Runs'],
      'a match keeps what is below it'
    );
    assert.deepEqual(
      filterTree(tree, 'CLUS').map((n) => n.label),
      ['Clusters'],
      'whatever the case'
    );
    assert.equal(filterTree(tree, '').length, tree.length);
    assert.deepEqual(filterTree(tree, 'nothing like it'), []);
  });
});

describe('permission levels', () => {
  const app = {
    path: 'a',
    label: 'Applications',
    actions: ['create', 'delete', 'deploy', 'detail', 'list', 'update'],
    implies: {},
    children: [],
  };
  const runs = {
    path: 'r',
    label: 'Runs',
    actions: ['detail', 'list', 'resume', 'terminate'],
    implies: {},
    children: [],
  };
  const shell = { path: 's', label: 'Cloud Shell', actions: ['create', 'delete'], implies: {}, children: [] };

  it('offers only the levels that differ on a resource', () => {
    assert.deepEqual(levelsFor(app), ['read', 'write', 'manage']);
    assert.deepEqual(levelsFor(runs), ['read', 'manage'], 'no create or update, so no write');
    assert.deepEqual(levelsFor(shell), ['write', 'manage'], 'nothing to read');
  });

  it('turns a level into actions', () => {
    assert.deepEqual(levelActions(app, 'read'), ['detail', 'list']);
    assert.deepEqual(levelActions(app, 'write'), ['create', 'detail', 'list', 'update']);
    assert.deepEqual(levelActions(app, 'manage'), ['*']);
  });

  it('reads actions back as a level, or custom', () => {
    assert.equal(levelOf(app, []), 'none');
    assert.equal(levelOf(app, ['list', 'detail']), 'read');
    assert.equal(levelOf(app, ['update', 'create', 'detail', 'list']), 'write');
    assert.equal(levelOf(app, ['*']), 'manage');
    assert.equal(levelOf(app, ['list', 'deploy']), 'custom');
  });
});
