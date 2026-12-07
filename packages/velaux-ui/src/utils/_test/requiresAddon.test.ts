import { expect } from 'chai';

import { choiceMissingAddon, choiceOptions, missingAddon, paramMissingAddon, pickerOption } from '../requiresAddon';

describe('requires addon', () => {
  it('names the addon when it is not enabled', () => {
    expect(missingAddon('keda', ['fluxcd'])).to.equal('keda');
  });

  it('is satisfied once the addon is enabled', () => {
    expect(missingAddon('keda', ['fluxcd', 'keda'])).to.equal(undefined);
  });

  it('is satisfied by an addon the form installs itself', () => {
    expect(missingAddon('keda', [], ['keda'])).to.equal(undefined);
  });

  it('asks nothing of a parameter without the hint', () => {
    expect(missingAddon(undefined, [])).to.equal(undefined);
    expect(missingAddon('', [])).to.equal(undefined);
  });

  it('blocks nothing while the enabled addons are unknown', () => {
    expect(missingAddon('keda', undefined)).to.equal(undefined);
  });

  it('reads a parameter style', () => {
    const param = { jsonKey: 'queueScaling', style: { colSpan: 12, requiresAddon: 'keda' } };
    expect(paramMissingAddon(param, [])).to.equal('keda');
    expect(paramMissingAddon(param, ['keda'])).to.equal(undefined);
    expect(paramMissingAddon({ jsonKey: 'replicas' }, [])).to.equal(undefined);
  });

  it('leaves an installWith field alone, since it installs the addon it names', () => {
    const param = { jsonKey: 'install.installWith', style: { colSpan: 12, requiresAddon: 'fluxcd' } };
    expect(paramMissingAddon(param, [])).to.equal(undefined);
  });

  it('offers a definition disabled, with the reason, until its addon is on', () => {
    const reason = (addon: string) => `Enable the ${addon} addon to use this`;
    const def = { name: 'keda-scaler', requiresAddon: 'keda' };
    expect(pickerOption(def, [], reason)).to.deep.equal({
      label: 'keda-scaler (Enable the keda addon to use this)',
      value: 'keda-scaler',
      disabled: true,
    });
    expect(pickerOption(def, ['keda'], reason)).to.deep.equal({ label: 'keda-scaler', value: 'keda-scaler' });
    expect(pickerOption({ name: 'webservice' }, [], reason)).to.deep.equal({
      label: 'webservice',
      value: 'webservice',
    });
  });

  it('keeps the current line mark and the type a crate definition is used by', () => {
    const reason = (addon: string) => `needs ${addon}`;
    const def = { name: 'keda-scaler-v1', type: 'keda-scaler', currentLine: true, requiresAddon: 'keda' };
    expect(pickerOption(def, [], reason, 'current')).to.deep.equal({
      label: 'keda-scaler (current) (needs keda)',
      value: 'keda-scaler',
      disabled: true,
    });
  });

  describe('on one choice', () => {
    const reason = (addon: string) => `Enable the ${addon} addon to use this`;
    const param = {
      jsonKey: 'secretSource',
      style: { colSpan: 12, optionsRequireAddon: { 'external-secret': 'external-secrets' } },
    };
    const options = [
      { label: 'config', value: 'config' },
      { label: 'external-secret', value: 'external-secret' },
    ];

    it('holds back only that choice, with the reason', () => {
      expect(choiceOptions(param, options, [], [], reason)).to.deep.equal([
        { label: 'config', value: 'config' },
        {
          label: 'external-secret (Enable the external-secrets addon to use this)',
          value: 'external-secret',
          disabled: true,
        },
      ]);
      expect(paramMissingAddon(param, [])).to.equal(undefined, 'the field stays editable');
    });

    it('offers it once the addon is enabled, or the form installs it', () => {
      expect(choiceOptions(param, options, ['external-secrets'], [], reason)).to.deep.equal(options);
      expect(choiceOptions(param, options, [], ['external-secrets'], reason)).to.deep.equal(options);
    });

    it('holds back nothing while the enabled addons are unknown', () => {
      expect(choiceOptions(param, options, undefined, [], reason)).to.deep.equal(options);
    });

    it('names the addon a chosen value still needs', () => {
      expect(choiceMissingAddon(param, 'external-secret', [])).to.equal('external-secrets');
      expect(choiceMissingAddon(param, 'config', [])).to.equal(undefined);
      expect(choiceMissingAddon(param, undefined, [])).to.equal(undefined);
    });

    it('matches a switch or a number by its value as text', () => {
      const scaling = { jsonKey: 'scaling', style: { optionsRequireAddon: { true: 'keda' } } };
      expect(choiceMissingAddon(scaling, true, [])).to.equal('keda');
      expect(choiceMissingAddon(scaling, false, [])).to.equal(undefined);
    });

    it('leaves an installWith field alone', () => {
      const installWith = { jsonKey: 'installWith', style: { optionsRequireAddon: { flux: 'fluxcd' } } };
      expect(choiceMissingAddon(installWith, 'flux', [])).to.equal(undefined);
    });
  });
});
