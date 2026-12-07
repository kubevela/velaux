import { expect } from 'chai';

import { latestByKey } from '../latest';

function deferred<T>() {
  let resolve: (v: T) => void = () => undefined;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

describe('latestByKey', () => {
  it('delivers only the newest result for a key, whatever order they resolve in', async () => {
    const latest = latestByKey<string | undefined>();
    const got: Array<string | undefined> = [];
    const older = deferred<string | undefined>();
    const newer = deferred<string | undefined>();
    const a = latest('image', older.promise, (v) => got.push(v));
    const b = latest('image', newer.promise, (v) => got.push(v));
    newer.resolve(undefined);
    older.resolve('Syntax error');
    await Promise.all([a, b]);
    expect(got).to.deep.equal([undefined]);
  });
  it('keeps keys apart', async () => {
    const latest = latestByKey<string>();
    const got: string[] = [];
    await Promise.all([
      latest('a', Promise.resolve('one'), (v) => got.push(v)),
      latest('b', Promise.resolve('two'), (v) => got.push(v)),
    ]);
    expect(got.sort()).to.deep.equal(['one', 'two']);
  });
});
