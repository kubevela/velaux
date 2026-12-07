// What a +ui:generate hint makes, in the browser: nothing generated here is
// sent anywhere but into the form.

import * as bcrypt from 'bcryptjs';

export type GenerateKind = 'password' | 'hex32' | 'bcrypt';

const kinds: string[] = ['password', 'hex32', 'bcrypt'];

export function generatable(kind?: string): kind is GenerateKind {
  return !!kind && kinds.includes(kind);
}

// RandomBytes gives n cryptographically random bytes.
export type RandomBytes = (n: number) => Uint8Array;

export const browserRandom: RandomBytes = (n) => window.crypto.getRandomValues(new Uint8Array(n));

const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789';

// randomPassword is letters and digits, each equally likely: a byte of 248
// or more is skipped, as 248 is the largest multiple of 62 a byte holds.
export function randomPassword(random: RandomBytes = browserRandom, length = 24): string {
  const limit = 256 - (256 % alphabet.length);
  let out = '';
  while (out.length < length) {
    for (const b of random(length - out.length)) {
      if (b < limit) {
        out += alphabet[b % alphabet.length];
      }
    }
  }
  return out;
}

// randomHex is 32 random bytes as hex, as `openssl rand -hex 32` gives.
export function randomHex(random: RandomBytes = browserRandom): string {
  return Array.from(random(32))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

// bcryptHash is the bcrypt hash of a password, at cost 10 unless told.
export function bcryptHash(password: string, rounds = 10): Promise<string> {
  return bcrypt.hash(password, rounds);
}
