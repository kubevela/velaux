import { expect } from 'chai';

import { chartSource, matchingVersions, versionOptions } from '../chartSource';

describe('chart source', () => {
  it('reads a repository and a chart', () => {
    expect(chartSource('chart:https://charts.jetstack.io/cert-manager')).to.deep.equal({
      repoURL: 'https://charts.jetstack.io',
      chart: 'cert-manager',
      listable: true,
    });
    expect(chartSource('chart:https://example.com/helm/charts/kro')).to.deep.equal({
      repoURL: 'https://example.com/helm/charts',
      chart: 'kro',
      listable: true,
    });
  });

  it('keeps an OCI repository to free text', () => {
    expect(chartSource('chart:oci://ghcr.io/akuity/kargo-charts/kargo')).to.deep.equal({
      repoURL: 'oci://ghcr.io/akuity/kargo-charts',
      chart: 'kargo',
      listable: false,
    });
  });

  it('is not a chart source otherwise', () => {
    expect(chartSource('clusters')).to.equal(undefined);
    expect(chartSource('chart:')).to.equal(undefined);
    expect(chartSource('chart:https://charts.jetstack.io/')).to.equal(undefined);
    expect(chartSource('chart:cert-manager')).to.equal(undefined);
    expect(chartSource(undefined)).to.equal(undefined);
  });

  it('offers the published versions, newest first, then what is typed', () => {
    const versions = [{ version: '1.15.0' }, { version: '1.16.1' }, { version: 'v1.16.0' }, { version: '1.16.1' }];
    expect(versionOptions(versions, '')).to.deep.equal(['1.16.1', 'v1.16.0', '1.15.0']);
    expect(versionOptions(versions, '~1.16.0')).to.deep.equal(['~1.16.0', '1.16.1', 'v1.16.0', '1.15.0']);
    expect(versionOptions(versions, '1.15.0')).to.deep.equal(['1.16.1', 'v1.16.0', '1.15.0']);
  });

  it('offers releases before pre-releases, each newest first', () => {
    const versions = [
      { version: '1.16.2' },
      { version: '1.17.0-rc.1' },
      { version: '1.17.0-alpha.1' },
      { version: '1.15.0' },
    ];
    expect(versionOptions(versions, '')).to.deep.equal(['1.16.2', '1.15.0', '1.17.0-rc.1', '1.17.0-alpha.1']);
  });

  it('shows every version while the field holds one, and the matches while typing', () => {
    const all = ['v1.16.2', 'v1.16.1', 'v1.15.0'];
    expect(matchingVersions(all, 'v1.16.2')).to.deep.equal(all);
    expect(matchingVersions(all, '')).to.deep.equal(all);
    expect(matchingVersions(all, undefined)).to.deep.equal(all);
    expect(matchingVersions(all, '1.16')).to.deep.equal(['1.16', 'v1.16.2', 'v1.16.1']);
    expect(matchingVersions(all, '~1.15.0')).to.deep.equal(['~1.15.0']);
  });
});
