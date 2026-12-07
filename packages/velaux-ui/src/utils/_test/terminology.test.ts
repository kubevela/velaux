import { expect } from 'chai';

import { applyTerminology, pluralOf } from '../terminology';

const terms = {
  Application: { singular: 'Service', plural: 'Services' },
  Environment: { singular: 'Stage', plural: 'Stages' },
  Target: { singular: 'Namespace', plural: 'Namespaces' },
  Cluster: { singular: 'Region', plural: 'Regions' },
};

describe('terminology', () => {
  it('renames singular and plural, keeping the case written', () => {
    expect(applyTerminology('Applications', terms)).to.equal('Services');
    expect(applyTerminology('New Application', terms)).to.equal('New Service');
    expect(applyTerminology('There are no applications', terms)).to.equal('There are no services');
    expect(applyTerminology('Bind Environments', terms)).to.equal('Bind Stages');
    expect(applyTerminology('CLUSTER', terms)).to.equal('REGION');
  });

  it('renames several words in one string', () => {
    expect(applyTerminology('Deploy the application to a target in each environment', terms)).to.equal(
      'Deploy the service to a namespace in each stage'
    );
  });

  it('renames whole words only', () => {
    expect(applyTerminology('targeting clusterVersion', terms)).to.equal('targeting clusterVersion');
    expect(applyTerminology('Multi-Cluster', terms)).to.equal('Multi-Region');
  });

  it('leaves text alone without terms', () => {
    expect(applyTerminology('Applications', {})).to.equal('Applications');
    expect(applyTerminology('', terms)).to.equal('');
  });

  it('skips a term without a singular or plural, rather than throwing', () => {
    const partial = {
      Cluster: { singular: '', plural: 'Regions' },
      Environment: { singular: 'Stage', plural: '' },
      Application: { singular: 'Service', plural: 'Services' },
    };
    expect(applyTerminology('Cluster', partial)).to.equal('Cluster');
    expect(applyTerminology('Clusters', partial)).to.equal('Regions');
    expect(applyTerminology('Environments', partial)).to.equal('Environments');
    expect(applyTerminology('environment', partial)).to.equal('stage');
    expect(applyTerminology('Applications', partial)).to.equal('Services');
  });

  it('skips a term that is not a term at all', () => {
    const odd = { '': { singular: 'X', plural: 'Xs' }, Cluster: null } as any;
    expect(applyTerminology('Clusters, status', odd)).to.equal('Clusters, status');
  });

  it('derives the plural the UI writes', () => {
    expect(pluralOf('Application')).to.equal('Applications');
    expect(pluralOf('Policy')).to.equal('Policies');
    expect(pluralOf('Address')).to.equal('Addresses');
  });
});
