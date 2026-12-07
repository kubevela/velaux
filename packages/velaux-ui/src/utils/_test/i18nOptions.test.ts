import { expect } from 'chai';
import i18next from 'i18next';

import { asWritten, i18nSeparators } from '../i18nOptions';

describe('i18n separators', () => {
  const t = async (translation: Record<string, string>) => {
    const i = i18next.createInstance();
    await i.init({ lng: 'en', resources: { en: { translation } }, ...i18nSeparators });
    return i.t.bind(i);
  };

  it('keeps a missing key with a colon whole', async () => {
    const tr = await t({});
    expect(tr('Managed by its addon: change it from the Addons page.')).to.equal(
      'Managed by its addon: change it from the Addons page.'
    );
    expect(tr('Workflow steps:')).to.equal('Workflow steps:');
  });

  it('finds a translated key with a colon', async () => {
    const tr = await t({ 'On: refresh live': '开: 实时刷新' });
    expect(tr('On: refresh live')).to.equal('开: 实时刷新');
  });
});

describe('asWritten', () => {
  const t = async (translation: Record<string, string>) => {
    const i = i18next.createInstance();
    i.use({ type: 'postProcessor', name: 'upper', process: (v: string) => v.replace('Application', 'App') });
    await i.init({ lng: 'en', resources: { en: { translation } }, ...i18nSeparators, postProcess: ['upper'] });
    return i;
  };

  it('keeps a Go template in untranslated help', async () => {
    const i = await t({});
    expect(asWritten(i, 'Name, such as {{.path.basename}}')).to.equal('Name, such as {{.path.basename}}');
    expect(asWritten(i, 'Name, such as {{ .path.basename }}')).to.equal('Name, such as {{ .path.basename }}');
  });

  it('keeps help with a colon or a link whole', async () => {
    const i = await t({});
    expect(asWritten(i, 'Server, such as {{.server}}. Default: in-cluster')).to.equal(
      'Server, such as {{.server}}. Default: in-cluster'
    );
    expect(asWritten(i, 'See https://argo-cd.readthedocs.io for more')).to.equal(
      'See https://argo-cd.readthedocs.io for more'
    );
  });

  it('translates text that has a translation', async () => {
    const i = await t({ Replicas: '副本数' });
    expect(asWritten(i, 'Replicas')).to.equal('副本数');
  });

  it('applies the post-processors, translated or not', async () => {
    const i = await t({});
    expect(asWritten(i, 'Application name, such as {{.name}}')).to.equal('App name, such as {{.name}}');
  });
});
