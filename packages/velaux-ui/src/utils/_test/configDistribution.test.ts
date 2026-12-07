import { expect } from 'chai';

import {
  deleteDistributionParams,
  distributionStepReason,
  distributionName,
  distributionRefusal,
  distributionTargets,
  reachesAll,
  targetNamespaces,
} from '../configDistribution';

const binding = (...targets: Array<[string, string?]>) => ({
  targets: targets.map(([clusterName, namespace]) => ({ cluster: { clusterName, namespace } })),
});

describe('config distribution for a picked Config', () => {
  it('shares its name with the Configs page', () => {
    expect(distributionName('hf-token')).to.equal('distribute-hf-token');
  });

  it("sends the Config to each of the application's targets once", () => {
    const got = distributionTargets([
      binding(['local', 'shop-dev'], ['eu', 'shop-prod']),
      binding(['local', 'shop-dev']),
    ]);
    expect(got).to.deep.equal([
      { clusterName: 'local', namespace: 'shop-dev' },
      { clusterName: 'eu', namespace: 'shop-prod' },
    ]);
  });

  it('keeps the targets the distribution already reaches', () => {
    const existing = { name: 'distribute-hf-token', targets: [{ clusterName: 'us', namespace: 'other-app' }] };
    const got = distributionTargets([binding(['local', 'shop-dev'])], existing);
    expect(got).to.deep.equal([
      { clusterName: 'us', namespace: 'other-app' },
      { clusterName: 'local', namespace: 'shop-dev' },
    ]);
    expect(reachesAll(got, existing)).to.equal(false);
  });

  it('needs no new distribution when every target is already reached', () => {
    const existing = { name: 'distribute-hf-token', targets: [{ clusterName: 'local', namespace: 'shop-dev' }] };
    const got = distributionTargets([binding(['local', 'shop-dev'])], existing);
    expect(reachesAll(got, existing)).to.equal(true);
    expect(reachesAll(got, undefined)).to.equal(false);
  });

  it('skips a target with no namespace and an application with none', () => {
    expect(distributionTargets([binding(['local']), { targets: undefined }])).to.deep.equal([]);
  });

  it('tells a ref-objects restriction from other refusals', () => {
    const restricted = {
      BusinessCode: 500,
      Message:
        'cannot create object: admission webhook "validating.core.oam.dev.v1beta1.applications" denied the request: \n  1) "spec.components[0].type": ComponentDefinition "ref-objects" is restricted and cannot be used from namespace "shop".',
    };
    expect(distributionRefusal(restricted)).to.equal('restricted');
    expect(distributionRefusal({ BusinessCode: 403, Message: '403 Forbidden' })).to.equal('failed');
    expect(distributionRefusal(undefined)).to.equal('failed');
  });

  it('names each target namespace once', () => {
    expect(
      targetNamespaces([
        { clusterName: 'local', namespace: 'shop-prod' },
        { clusterName: 'eu', namespace: 'shop-prod' },
        { clusterName: 'local', namespace: 'shop-dev' },
      ])
    ).to.equal('shop-prod, shop-dev');
  });
});

describe('deleting a distribution', () => {
  it('deletes the copies unless asked to keep them', () => {
    expect(deleteDistributionParams(false)).to.deep.equal({});
    expect(deleteDistributionParams(true)).to.deep.equal({ params: { keepCopies: true } });
  });
});

describe("a distribution step's reason", () => {
  it('is the innermost error, without the apply wrapper', () => {
    const message =
      'function call error for deploy: Found 1 errors. [(error encountered in cluster local: Dispatch: pre-dispatch dryrun failed: Found 1 errors. [(cannot apply ApplyOption: Secret shop-prod/hf-token exists but not managed by any application now)])]';
    expect(distributionStepReason(message)).to.equal(
      'Secret shop-prod/hf-token exists but not managed by any application now'
    );
  });

  it('is the message itself when nothing is nested', () => {
    expect(distributionStepReason('cluster eu-1 is not ready')).to.equal('cluster eu-1 is not ready');
  });
});
