import 'mocha';
import { assert } from 'chai';

import { canGenerate, erasures, expiresAtFor, scimEndpoint, scimExpiry, secretState, userGroups } from './scim';

const now = new Date('2026-11-26T12:00:00Z');
const secret = (id: string, expiresAt?: string) => ({
  id,
  creator: 'admin',
  createTime: '2026-11-01T00:00:00Z',
  expiresAt,
});

describe('SCIM settings', () => {
  it('gives the endpoint to paste into the identity provider', () => {
    assert.equal(scimEndpoint('https://velaux.example.com'), 'https://velaux.example.com/scim/v2');
    assert.equal(scimEndpoint('https://velaux.example.com/'), 'https://velaux.example.com/scim/v2');
  });

  it('counts a secret live until it expires', () => {
    assert.equal(secretState(secret('a'), now), 'live');
    assert.equal(secretState(secret('a', '2027-01-01T00:00:00Z'), now), 'live');
    assert.equal(secretState(secret('a', '2026-11-26T11:59:59Z'), now), 'expired');
    assert.equal(secretState(secret('a', '0001-01-01T00:00:00Z'), now), 'live', 'Go writes no expiry as the zero time');
  });

  it('offers another secret only while fewer than two are live', () => {
    assert.isTrue(canGenerate([], now));
    assert.isTrue(canGenerate([secret('a')], now));
    assert.isFalse(canGenerate([secret('a'), secret('b')], now));
    assert.isTrue(canGenerate([secret('a'), secret('b', '2026-01-01T00:00:00Z')], now), 'an expired one makes room');
  });

  it('turns an expiry choice into a time, or none', () => {
    assert.isUndefined(expiresAtFor(0, now));
    assert.equal(expiresAtFor(90, now), '2027-02-24T12:00:00.000Z');
  });

  it('shows where each of a user’s groups comes from', () => {
    assert.deepEqual(userGroups({ name: 'k', signInGroups: ['dev', 'authors'], scimGroups: ['authors', 'writers'] }), [
      { name: 'dev', from: 'sign-in' },
      { name: 'authors', from: 'both' },
      { name: 'writers', from: 'scim' },
    ]);
    assert.deepEqual(userGroups({ name: 'k' }), []);
  });
});

describe('erasures', () => {
  const current = (storeDetails: boolean, fields: string[], held: Record<string, number>) => ({
    storeDetails,
    fields,
    onDelete: 'clear',
    held,
  });

  it('lists each field switched off that users hold, with how many', () => {
    const now = current(true, ['givenName', 'title', 'department'], { givenName: 3, title: 1 });
    assert.deepEqual(erasures(now, { storeDetails: true, fields: ['givenName'], onDelete: 'clear' }), [
      { field: 'title', label: 'Job title', users: 1 },
    ]);
  });

  it('counts the master switch off as every field off', () => {
    const now = current(true, ['givenName', 'title'], { givenName: 3, title: 1 });
    assert.deepEqual(
      erasures(now, { storeDetails: false, fields: ['givenName', 'title'], onDelete: 'clear' }).map((e) => e.field),
      ['givenName', 'title']
    );
  });

  it('warns of nothing where no one holds the field, or it stays on', () => {
    const now = current(true, ['givenName', 'department'], { givenName: 2 });
    assert.deepEqual(erasures(now, { storeDetails: true, fields: ['givenName'], onDelete: 'mask' }), []);
  });
});

describe('scimExpiry', () => {
  const inDays = (d: number) => new Date(now.getTime() + d * 86400000).toISOString();

  it('is quiet with no secrets, or one that never ends', () => {
    assert.deepEqual(scimExpiry([], now), { state: 'ok' });
    assert.deepEqual(scimExpiry([secret('a', '0001-01-01T00:00:00Z'), secret('b', inDays(3))], now), { state: 'ok' });
    assert.deepEqual(scimExpiry([secret('a')], now), { state: 'ok' });
  });

  it('is quiet while some secret lasts beyond the warning', () => {
    assert.deepEqual(scimExpiry([secret('a', inDays(3)), secret('b', inDays(60))], now), { state: 'ok' });
    assert.deepEqual(scimExpiry([secret('a', inDays(15))], now), { state: 'ok' });
  });

  it('warns when the last secret ends within 14 days', () => {
    assert.deepEqual(scimExpiry([secret('a', inDays(3)), secret('b', inDays(10))], now), {
      state: 'soon',
      endsAt: new Date(inDays(10)),
    });
  });

  it('says SCIM has stopped once every secret has ended', () => {
    assert.deepEqual(scimExpiry([secret('a', inDays(-1)), secret('b', inDays(-5))], now), {
      state: 'ended',
      endsAt: new Date(inDays(-1)),
    });
  });
});
