import { expect } from 'chai';

import { ageText, groupHubs, hasLabels, labelPairs, oldestRead, parseLabels, shownCount } from '../hubReads';

describe('shownCount', () => {
  it('shows up to max, then the rest behind "+N more"', () => {
    expect(shownCount(50, 5, false)).to.equal(5);
    expect(shownCount(50, 5, true)).to.equal(50);
    expect(shownCount(3, 5, false)).to.equal(3);
  });
  it('never hides just one', () => {
    expect(shownCount(6, 5, false)).to.equal(6);
  });
});

describe('groupHubs', () => {
  const hubs = [
    { name: 'us-2', labels: { region: 'us-east-1', env: 'prod' } },
    { name: 'lab' },
    { name: 'eu', alias: 'EU West', labels: { region: 'eu-west-1', env: 'prod' } },
    { name: 'us-1', alias: 'Alpha', labels: { region: 'us-east-1', env: 'dev' } },
  ];
  it('groups hubs by a label, groups and hubs in name order, hubs without it last', () => {
    expect(groupHubs(hubs, 'region').map((g) => [g.value, g.hubs.map((h) => h.name)])).to.deep.equal([
      ['eu-west-1', ['eu']],
      ['us-east-1', ['us-1', 'us-2']],
      ['', ['lab']],
    ]);
    expect(groupHubs(hubs, 'env').map((g) => g.value)).to.deep.equal(['dev', 'prod', '']);
  });
  it('is one group with no key', () => {
    expect(groupHubs(hubs, '')).to.have.length(1);
  });
});

describe('hub labels', () => {
  it('writes labels as key=value pairs, in key order', () => {
    expect(labelPairs({ region: 'eu-west-1', env: 'prod' })).to.deep.equal(['env=prod', 'region=eu-west-1']);
    expect(labelPairs(undefined)).to.deep.equal([]);
  });
  it('reads pairs back, refusing what is not a Kubernetes label', () => {
    expect(parseLabels(['env=prod', 'example.com/team=payments'])).to.deep.equal({
      env: 'prod',
      'example.com/team': 'payments',
    });
    expect(parseLabels(['env=prod', 'not a pair'])).to.equal(undefined);
    expect(parseLabels(['env=no spaces'])).to.equal(undefined);
    expect(parseLabels(['=x'])).to.equal(undefined);
  });
  it('matches a hub holding every chosen pair', () => {
    const h = { labels: { env: 'prod', region: 'eu-west-1' } };
    expect(hasLabels(h, [])).to.equal(true);
    expect(hasLabels(h, ['env=prod'])).to.equal(true);
    expect(hasLabels(h, ['env=prod', 'region=us-east-1'])).to.equal(false);
    expect(hasLabels({}, ['env=prod'])).to.equal(false);
  });
});

describe('oldestRead and ageText', () => {
  it('finds the oldest answer among hubs that gave one', () => {
    expect(oldestRead([{ readAt: '2026-11-24T10:05:00Z' }, {}, { readAt: '2026-11-24T10:01:00Z' }])).to.equal(
      Date.parse('2026-11-24T10:01:00Z')
    );
    expect(oldestRead([{}])).to.equal(undefined);
  });
  it('says how old an answer is, once it is worth saying', () => {
    expect(ageText(20 * 1000)).to.equal('');
    expect(ageText(90 * 1000)).to.equal('1 min ago');
    expect(ageText(7 * 60 * 1000)).to.equal('7 min ago');
  });
});
