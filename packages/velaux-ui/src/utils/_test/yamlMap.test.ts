import { expect } from 'chai';

import { dumpYAMLMap, parseYAMLMap } from '../yamlMap';

describe('parseYAMLMap', () => {
  it('reads a map, nested values and all', () => {
    const text = 'replicaCount: 2\nimage:\n  tag: "1.2"\n  pullPolicy: IfNotPresent\ntolerations:\n  - key: gpu\n';
    expect(parseYAMLMap(text)).to.deep.equal({
      value: {
        replicaCount: 2,
        image: { tag: '1.2', pullPolicy: 'IfNotPresent' },
        tolerations: [{ key: 'gpu' }],
      },
    });
  });

  it('keeps a date as the string it was written as', () => {
    expect(parseYAMLMap('since: 2026-12-02\n')).to.deep.equal({ value: { since: '2026-12-02' } });
  });

  it('reads an empty map as a value, not as unset', () => {
    expect(parseYAMLMap('{}')).to.deep.equal({ value: {} });
  });

  it('unsets the field for empty text, blank lines or only comments', () => {
    expect(parseYAMLMap('')).to.deep.equal({});
    expect(parseYAMLMap('  \n\n')).to.deep.equal({});
    expect(parseYAMLMap('# nothing yet\n')).to.deep.equal({});
    expect(parseYAMLMap('~')).to.deep.equal({});
  });

  it('refuses a list', () => {
    const got = parseYAMLMap('- a\n- b\n');
    expect(got.value).to.equal(undefined);
    expect(got.error).to.contain('not a list');
  });

  it('refuses a scalar', () => {
    expect(parseYAMLMap('just text').error).to.contain('not a single string');
    expect(parseYAMLMap('42').error).to.contain('not a single number');
    expect(parseYAMLMap('true').error).to.contain('not a single boolean');
  });

  it('refuses text that is not YAML, saying where', () => {
    const got = parseYAMLMap('image:\n  tag: [1.2\n');
    expect(got.value).to.equal(undefined);
    expect(got.error).to.match(/line \d+/);
  });

  it('refuses a key given twice', () => {
    expect(parseYAMLMap('a: 1\na: 2\n').error).to.contain('duplicated mapping key');
  });
});

describe('dumpYAMLMap', () => {
  it('is empty for an unset field', () => {
    expect(dumpYAMLMap(undefined)).to.equal('');
    expect(dumpYAMLMap(null)).to.equal('');
  });

  it('round-trips a value through the editor text', () => {
    const value = { image: { tag: '1.2' }, replicaCount: 2, enabled: 'yes', since: '2026-12-02' };
    expect(parseYAMLMap(dumpYAMLMap(value))).to.deep.equal({ value });
  });

  it('does not fold long strings', () => {
    const long = 'x'.repeat(120);
    expect(dumpYAMLMap({ long })).to.equal(`long: ${long}\n`);
  });
});
