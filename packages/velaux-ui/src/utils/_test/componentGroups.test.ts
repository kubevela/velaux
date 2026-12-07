import 'mocha';
import { assert } from 'chai';

import { transComponentDefinitions } from '../utils';

describe('component type groups', () => {
  it('leaves out a group with no types', () => {
    const groups = transComponentDefinitions([{ name: 'webapp' } as any]);
    assert.deepEqual(
      groups.map((g) => g.label),
      ['Custom']
    );
  });

  it('keeps the groups in order where each has types', () => {
    const groups = transComponentDefinitions([
      { name: 'webapp' } as any,
      { name: 'webservice' } as any,
      { name: 'rds', workloadType: 'configurations.terraform.core.oam.dev' } as any,
    ]);
    assert.deepEqual(
      groups.map((g) => g.label),
      ['Core', 'Custom', 'Cloud']
    );
  });

  it("offers a crate's definition by its type", () => {
    const groups = transComponentDefinitions([
      { name: 'kserve-v1alpha1-inference-service', type: 'kserve/v1alpha1/inference-service' } as any,
    ]);
    assert.deepEqual(groups[0].children, [
      { label: 'kserve/v1alpha1/inference-service', value: 'kserve/v1alpha1/inference-service' },
    ]);
  });

  it('offers a type whose addon is not enabled disabled, saying why', () => {
    const addons = { enabled: ['fluxcd'], reason: (a: string) => `Enable the ${a} addon to use this` };
    const groups = transComponentDefinitions([{ name: 'scaled-job', requiresAddon: 'keda' } as any], 'current', addons);
    assert.deepEqual(groups[0].children, [
      { label: 'scaled-job (Enable the keda addon to use this)', value: 'scaled-job', disabled: true },
    ]);
    const on = transComponentDefinitions([{ name: 'scaled-job', requiresAddon: 'keda' } as any], 'current', {
      ...addons,
      enabled: ['keda'],
    });
    assert.deepEqual(on[0].children, [{ label: 'scaled-job', value: 'scaled-job' }]);
  });
});
