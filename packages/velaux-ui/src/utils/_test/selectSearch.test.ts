import { expect } from 'chai';

import { matchesChoice, searchable, SEARCH_THRESHOLD } from '../selectSearch';

describe('select search', () => {
  const kinesis = { label: 'AWS Kinesis Stream', value: 'aws-kinesis-stream' };
  const kafka = { label: 'Apache Kafka', value: 'kafka' };

  it('takes a search only past the threshold', () => {
    expect(searchable(new Array(SEARCH_THRESHOLD).fill(kafka))).to.equal(false);
    expect(searchable(new Array(SEARCH_THRESHOLD + 1).fill(kafka))).to.equal(true);
    expect(searchable([])).to.equal(false);
  });

  it('matches the label shown, case ignored', () => {
    expect(matchesChoice('kin', kinesis)).to.equal(true);
    expect(matchesChoice('KINESIS str', kinesis)).to.equal(true);
    expect(matchesChoice('kin', kafka)).to.equal(false);
  });

  it('matches the value as written', () => {
    expect(matchesChoice('aws-kinesis', kinesis)).to.equal(true);
    expect(matchesChoice('aws-kinesis', { label: 'Kinesis', value: 'aws-kinesis-stream' })).to.equal(true);
  });

  it('matches a number or boolean value', () => {
    expect(matchesChoice('3', { label: 'Three replicas', value: 3 })).to.equal(true);
    expect(matchesChoice('tru', { label: 'On', value: true })).to.equal(true);
  });

  it('keeps every choice while nothing is typed', () => {
    expect(matchesChoice('', kafka)).to.equal(true);
    expect(matchesChoice('  ', kinesis)).to.equal(true);
  });

  it('reads a typed regex character as itself', () => {
    expect(matchesChoice('(', kafka)).to.equal(false);
    expect(matchesChoice('.', { label: 'v1.2', value: 'v1.2' })).to.equal(true);
  });
});
