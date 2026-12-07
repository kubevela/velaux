import 'mocha';
import { assert } from 'chai';

import { equalArray } from '../common';
import { match, resourceMatch, ResourceName } from '../permission';

describe('test permission', () => {
  it('test resourceMatch', () => {
    assert.equal(resourceMatch(new ResourceName('project:*'), new ResourceName('project:*')), true);
    assert.equal(
      resourceMatch(new ResourceName('projects:abc/application:bcd'), new ResourceName('projects:*/application:*')),
      true
    );
  });
});

describe('test util', () => {
  it('test equal the array', () => {
    assert.equal(equalArray(['a', 'b'], ['b', 'a']), true);
    assert.equal(equalArray(['b'], ['b', 'a']), false);
    assert.equal(equalArray(undefined, ['b', 'a']), false);
  });
});

describe('detail and its read parts', () => {
  const allow = (...actions: string[]) => ({
    name: 'p',
    alias: '',
    resources: ['project:shop/config:*'],
    actions,
    effect: 'Allow',
    createTime: '',
    updateTime: '',
  });
  const asking = (action: string) => ({ resource: 'project:shop/config:db', action });
  it('covers each read part with detail, as the server does', () => {
    for (const part of ['health', 'status', 'resources', 'schema', 'spec']) {
      assert.isTrue(match(asking(part), allow('detail')), part);
      assert.isFalse(match(asking('detail'), allow(part)), part);
    }
  });
  it("leaves a config's values to properties", () => {
    assert.isFalse(match(asking('properties'), allow('detail', 'list')));
    assert.isTrue(match(asking('properties'), allow('properties')));
    assert.isTrue(match(asking('properties'), allow('*')));
  });
});

describe('update covers apply', () => {
  it('lets update apply a definition, and apply alone nothing else', () => {
    const update = { name: 'd', resources: ['definition:*'], actions: ['update'] } as any;
    const apply = { name: 'd', resources: ['definition:*'], actions: ['apply'] } as any;
    assert.isTrue(match({ resource: 'definition:webservice', action: 'apply' }, update));
    assert.isFalse(match({ resource: 'definition:webservice', action: 'update' }, apply));
  });
});
