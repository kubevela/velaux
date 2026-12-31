import { expect } from 'chai';
import type { UIParam } from '@velaux/data';

import { errorTabs, formTabs, General, hidesAsAdvanced, isShort, tabOf, takesSeveral } from '../formLayout';

const p = (jsonKey: string, uiType: string, extra: Partial<UIParam> = {}): UIParam => ({
  jsonKey,
  label: jsonKey[0].toUpperCase() + jsonKey.substring(1),
  sort: 0,
  uiType,
  ...extra,
});

describe('form layout', () => {
  it('takes several choices for a list, and one for anything else', () => {
    const style = { colSpan: 0, optionsFrom: 'clusters' };
    expect(takesSeveral(p('clusters', 'Strings', { style }))).to.equal(true);
    expect(takesSeveral(p('cluster', 'Input', { style }))).to.equal(false);
  });

  describe('isShort', () => {
    it('shares a row for narrow widgets only', () => {
      expect(isShort(p('replicas', 'Number'))).to.equal(true);
      expect(isShort(p('cpu', 'CPU'))).to.equal(true);
      expect(isShort(p('queue', 'Input', { style: { colSpan: 0, optionsFrom: 'configs:x' } }))).to.equal(true);
      expect(isShort(p('cmd', 'Strings'))).to.equal(false);
      expect(isShort(p('spec', 'YAML'))).to.equal(false);
      expect(isShort(p('labels', 'KV'))).to.equal(false);
    });

    it('follows a +ui:colSpan where one is set', () => {
      expect(isShort(p('name', 'Input', { style: { colSpan: 24 } }))).to.equal(false);
      expect(isShort(p('args', 'Strings', { style: { colSpan: 12 } }))).to.equal(true);
    });

    it('keeps a map of switches on its own row', () => {
      const bools = p('gates', 'KV', { additionalParameter: p('v', 'Switch') });
      expect(isShort(bools)).to.equal(false);
    });
  });

  describe('hidesAsAdvanced', () => {
    it('hides only a param marked advanced, however many fields a form has', () => {
      expect(hidesAsAdvanced(p('a', 'Input'), false)).to.equal(false);
      expect(hidesAsAdvanced(p('a', 'Input', { style: { colSpan: 0, advanced: true } }), false)).to.equal(true);
      expect(hidesAsAdvanced(p('a', 'Input', { style: { colSpan: 0, advanced: true } }), true)).to.equal(false);
    });
  });

  describe('tabOf', () => {
    const tasks = p('tasks', 'Structs', { subParameters: [p('name', 'Input')] });
    const persistence = p('persistence', 'Group', { subParameters: [p('enabled', 'Switch'), p('size', 'Input')] });
    const plugins = p('plugins', 'Group', { subParameters: [p('ssh', 'Switch'), p('pytorch', 'Group')] });

    it('puts a section in its own tab', () => {
      expect(tabOf(p('nodeSelector', 'KV', { style: { colSpan: 0, section: 'Pods' } }))).to.equal('Pods');
      expect(tabOf(p('image', 'Input', { style: { colSpan: 0, section: 'Pods' } }))).to.equal('Pods');
    });

    it('gives a list of objects its own tab', () => {
      expect(tabOf(tasks)).to.equal('Tasks');
      expect(tabOf(p('cmd', 'Strings'))).to.equal(General);
    });

    it('gives a group its own tab only when it holds more than short fields', () => {
      expect(tabOf(plugins)).to.equal('Plugins');
      expect(tabOf(persistence)).to.equal(General);
    });

    it('keeps advanced and conditional params in General', () => {
      expect(tabOf({ ...tasks, style: { colSpan: 0, advanced: true } })).to.equal(General);
      expect(tabOf({ ...plugins, conditions: [{ jsonKey: 'mode', op: '==', value: 'x' }] })).to.equal(General);
    });

    it('lets a section move an advanced param into a tab', () => {
      expect(tabOf(p('tolerations', 'Structs', { style: { colSpan: 0, advanced: true, section: 'Pods' } }))).to.equal(
        'Pods'
      );
    });
  });

  describe('formTabs', () => {
    const queue = p('queue', 'Input');
    const tasks = p('tasks', 'Structs', { subParameters: [p('name', 'Input')], validate: { required: true } });
    const policies = p('policies', 'Structs', { subParameters: [p('event', 'Select')] });

    it('lists General first, then the rest in schema order, starring required ones', () => {
      expect(formTabs([tasks, queue, policies])).to.deep.equal([
        { name: General, required: false },
        { name: 'Tasks', required: true },
        { name: 'Policies', required: false },
      ]);
    });

    it('has no tabs for a form with only one', () => {
      expect(formTabs([queue, p('replicas', 'Number')])).to.deep.equal([]);
      expect(formTabs([tasks])).to.deep.equal([]);
    });

    it('leaves out General when nothing sits in it', () => {
      expect(formTabs([tasks, policies]).map((t) => t.name)).to.deep.equal(['Tasks', 'Policies']);
    });

    it('names the tabs holding errors, in tab order', () => {
      const shown = [tasks, queue, policies];
      expect(errorTabs(formTabs(shown), shown, ['policies', 'queue'])).to.deep.equal([General, 'Policies']);
      expect(errorTabs(formTabs(shown), shown, [])).to.deep.equal([]);
    });
  });
});
