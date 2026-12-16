import { expect } from 'chai';

import type { UIParam } from '@velaux/data';
import { alwaysOn, needsInput } from '../needsInput';

const field = (jsonKey: string, uiType: string, validate: UIParam['validate'], subParameters?: UIParam[]): UIParam => ({
  jsonKey,
  label: jsonKey,
  sort: 0,
  uiType,
  validate,
  subParameters,
});

// The vector addon's relay: a struct that isn't optional, whose fields all default.
const relay = field('relay', 'Group', { required: true }, [
  field('replicas', 'Number', { defaultValue: 2 }),
  field('fromAggregators', 'Switch', { defaultValue: true }),
]);
const issuer = field('issuer', 'Group', { required: true }, [field('name', 'Input', { required: true })]);
const optional = field('tls', 'Group', {}, [field('secret', 'Input', { required: true })]);

describe('needsInput', () => {
  it('asks for a required field', () => {
    expect(needsInput(field('image', 'Input', { required: true }))).to.equal(true);
    expect(needsInput(field('image', 'Input', {}))).to.equal(false);
    expect(needsInput(field('image', 'Input', undefined))).to.equal(false);
  });

  it('asks for a required group only when a field in it needs input', () => {
    expect(needsInput(relay)).to.equal(false);
    expect(needsInput(issuer)).to.equal(true);
    expect(needsInput(field('outer', 'Group', { required: true }, [relay]))).to.equal(false);
    expect(needsInput(field('outer', 'Group', { required: true }, [issuer]))).to.equal(true);
  });

  it('never asks for an optional group', () => {
    expect(needsInput(optional)).to.equal(false);
  });
});

describe('alwaysOn', () => {
  it('is a required group with nothing to type: drawn open, with no switch', () => {
    expect(alwaysOn(relay)).to.equal(true);
    expect(alwaysOn(issuer)).to.equal(false);
    expect(alwaysOn(optional)).to.equal(false);
    expect(alwaysOn(field('image', 'Input', { required: true }))).to.equal(false);
  });
});
