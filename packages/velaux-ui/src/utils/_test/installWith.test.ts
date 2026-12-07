import { expect } from 'chai';

import { installOption, isInstallWithField } from '../installWith';

const icons = {
  fluxcd: 'https://example.com/flux.svg',
  argocd: 'https://example.com/argo.svg',
  rancher: 'https://example.com/r.svg',
};

describe('install options', () => {
  it('applies to a field called installWith, at any depth', () => {
    expect(isInstallWithField('installWith')).to.equal(true);
    expect(isInstallWithField('install.installWith')).to.equal(true);
    expect(isInstallWithField('install')).to.equal(false);
  });

  it('shows vela as KubeVela, with our own logo', () => {
    expect(installOption('vela', 'vela', icons)).to.deep.equal({ value: 'vela', label: 'KubeVela', kubevela: true });
    expect(installOption('kubevela', 'kubevela', icons).kubevela).to.equal(true);
  });

  it('shows flux and argo with their addons icons, whichever spelling', () => {
    expect(installOption('flux', 'flux', icons)).to.deep.equal({ value: 'flux', label: 'Flux', icon: icons.fluxcd });
    expect(installOption('fluxcd', 'fluxcd', icons).icon).to.equal(icons.fluxcd);
    expect(installOption('argo', 'argo', icons)).to.deep.equal({ value: 'argo', label: 'Argo CD', icon: icons.argocd });
    expect(installOption('argocd', 'argocd', icons).label).to.equal('Argo CD');
  });

  it('uses an addon of the same name for anything else, and the label as given', () => {
    expect(installOption('rancher', 'Rancher Fleet', icons)).to.deep.equal({
      value: 'rancher',
      label: 'Rancher Fleet',
      icon: icons.rancher,
    });
    expect(installOption('helm', 'helm', icons)).to.deep.equal({ value: 'helm', label: 'helm' });
  });

  it('keeps the name without an icon when the addon is not in any registry', () => {
    expect(installOption('flux', 'flux', {})).to.deep.equal({ value: 'flux', label: 'Flux' });
  });
});
