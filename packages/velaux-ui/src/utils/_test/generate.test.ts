import { expect } from 'chai';
import * as bcrypt from 'bcryptjs';
import { randomBytes } from 'crypto';

import { bcryptHash, generatable, randomHex, randomPassword } from '../generate';

const random = (n: number) => new Uint8Array(randomBytes(n));

describe('generate', () => {
  it('makes a password of letters and digits', () => {
    const p = randomPassword(random);
    expect(p).to.match(/^[A-Za-z0-9]{24}$/);
    expect(randomPassword(random)).to.not.equal(p);
  });

  it('reads past bytes that would bias the alphabet', () => {
    // 248 and up are refused, so only the 61 that follow are used.
    let calls = 0;
    const biased = (n: number) => {
      calls++;
      return new Uint8Array(n).fill(calls === 1 ? 250 : 61);
    };
    expect(randomPassword(biased, 4)).to.equal('9999');
    expect(calls).to.equal(2);
  });

  it('makes 32 random bytes as hex', () => {
    const h = randomHex(random);
    expect(h).to.match(/^[0-9a-f]{64}$/);
    expect(randomHex(() => new Uint8Array(32).fill(255))).to.equal('f'.repeat(64));
  });

  it('hashes a password with bcrypt', async () => {
    const hash = await bcryptHash('correct horse', 4);
    expect(hash).to.match(/^\$2a\$04\$/);
    expect(bcrypt.compareSync('correct horse', hash)).to.equal(true);
    expect(bcrypt.compareSync('wrong', hash)).to.equal(false);
  });

  it('knows the kinds it can make', () => {
    expect(generatable('password')).to.equal(true);
    expect(generatable('hex32')).to.equal(true);
    expect(generatable('bcrypt')).to.equal(true);
    expect(generatable('uuid')).to.equal(false);
    expect(generatable(undefined)).to.equal(false);
  });
});
