import 'mocha';
import { assert } from 'chai';

import { actionsFor, keptInOneProject, projectLabel, resourceType, ruleText, subjectLabel } from './sets';

describe('permission sets', () => {
  it('names a subject by its kind', () => {
    assert.equal(subjectLabel({ kind: 'user', name: 'dana' }), 'User dana');
    assert.equal(subjectLabel({ kind: 'group', name: 'eu-devs' }), 'Group eu-devs');
    assert.equal(subjectLabel({ kind: 'serviceAccount', name: 'ci' }), 'Service account ci');
  });

  it('names every project', () => {
    assert.equal(projectLabel('*'), 'Every project');
    assert.equal(projectLabel('shop'), 'shop');
  });

  it('reads a resource type from a path or a pattern', () => {
    assert.equal(resourceType('project:{projectName}/application:*'), 'project/application');
    assert.equal(resourceType('project:{projectName}/application:{appName}'), 'project/application');
    assert.equal(resourceType('definition:*'), 'definition');
  });

  it('offers the actions routes check on a resource, and *', () => {
    const known = [
      { resource: 'project:{projectName}/application:{appName}', actions: ['detail', 'list', 'health'] },
      { resource: 'definition:{definitionName}', actions: ['list', 'schema'] },
    ];
    assert.deepEqual(actionsFor('project:{projectName}/application:*', known), ['*', 'detail', 'health', 'list']);
    assert.deepEqual(actionsFor('cluster:*', known), ['*']);
  });

  it('keeps only project rules in a grant to one project, as the server does', () => {
    assert.equal(keptInOneProject({ resources: ['project:{projectName}/application:*'], actions: ['list'] }), true);
    assert.equal(keptInOneProject({ resources: ['project:{projectName}'], actions: ['detail'] }), true);
    assert.equal(keptInOneProject({ resources: ['definition:*'], actions: ['list'] }), false);
    assert.equal(
      keptInOneProject({ resources: ['project:{projectName}/application:*', 'cluster:*'], actions: ['list'] }),
      false
    );
  });

  it('writes a rule out', () => {
    assert.equal(ruleText({ resources: ['definition:*'], actions: ['list', 'schema'] }), 'Allow list, schema');
    assert.equal(ruleText({ resources: ['config:*'], actions: ['properties'], effect: 'Deny' }), 'Deny properties');
  });
});
