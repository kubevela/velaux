/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package service

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
)

// fzPortalNow is when every fuzzed portal token is signed.
var fzPortalNow = time.Unix(1795000000, 0)

// fzPortalKeys are two fixed portal keys, A and B, so a corpus entry signs
// the same token on every run.
func fzPortalKeys() (ed25519.PrivateKey, string, ed25519.PrivateKey, string) {
	a := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0xa}, ed25519.SeedSize))
	b := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0xb}, ed25519.SeedSize))
	return a, base64.StdEncoding.EncodeToString(a.Public().(ed25519.PublicKey)),
		b, base64.StdEncoding.EncodeToString(b.Public().(ed25519.PublicKey))
}

// Kinds of portal token: three identities, a groups token and a limit token.
const (
	fzKindPerson = iota
	fzKindService
	fzKindJob
	fzKindGroups
	fzKindLimit
	fzKinds
)

// fzSignPortal signs a token of kind with key, for keyID, from at, lasting lifetime.
func fzSignPortal(tb testing.TB, kind int, key ed25519.PrivateKey, keyID, who string, at time.Time, lifetime time.Duration) string {
	tb.Helper()
	var tok string
	var err error
	switch kind {
	case fzKindPerson:
		tok, err = signPortalIdentity(key, keyID, "portal-abc", who, at, lifetime)
	case fzKindService:
		tok, err = signPortalServiceAccount(key, keyID, who, at, lifetime)
	case fzKindJob:
		tok, err = signPortalJob(key, keyID, who, "ci-job-token", at, lifetime)
	case fzKindGroups:
		tok, err = signPortalGroups(key, keyID, who, []string{"Engineering", "Ops"}, at, lifetime)
	case fzKindLimit:
		tok, err = signPortalLimit(key, keyID, []string{"applications-read"}, []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}, at, lifetime)
	}
	require.NoError(tb, err)
	return tok
}

// fzWho is who a valid token of kind names: a service account or an email.
func fzWho(kind int) string {
	if kind == fzKindService || kind == fzKindJob {
		return "ci-bot"
	}
	return "kilgore@example.com"
}

// fzPortalVerifies is which of the three verifiers take token from portalKey, for keyID, at now.
func fzPortalVerifies(portalKey, token, keyID string, now time.Time) (identity, groups, limit bool) {
	_, ierr := verifyPortalIdentity(portalKey, token, keyID, now)
	_, gerr := verifyPortalGroups(portalKey, token, keyID, now)
	_, lerr := verifyPortalLimit(portalKey, token, keyID, now)
	return ierr == nil, gerr == nil, lerr == nil
}

// fzVerifierFor is which verifier takes a token of kind: 0 identity, 1 groups, 2 limit.
func fzVerifierFor(kind int) int {
	switch kind {
	case fzKindGroups:
		return 1
	case fzKindLimit:
		return 2
	}
	return 0
}

// fzSegments are a compact JWS's three segments, decoded; nil where one does
// not decode. Whitespace is dropped first, as the JWS parser drops it.
func fzSegments(token string) [][]byte {
	token = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, token)
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	out := make([][]byte, 3)
	for i, p := range parts {
		b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p, "="))
		if err != nil {
			return nil
		}
		out[i] = b
	}
	return out
}

// FuzzPortalTokenTamper checks a portal token altered in one byte, or with
// one byte inserted, never verifies as anything it did not say before.
func FuzzPortalTokenTamper(f *testing.F) {
	for kind := 0; kind < fzKinds; kind++ {
		for _, pos := range []uint16{0, 10, 40, 100, 200, 300, 1000} {
			f.Add(uint8(kind), pos, byte('A'), false)
			f.Add(uint8(kind), pos, byte('.'), true)
		}
		f.Add(uint8(kind), uint16(65535), byte('B'), false)
		f.Add(uint8(kind), uint16(65535), byte('='), true)
	}
	keyA, pubA, _, _ := fzPortalKeys()
	now := fzPortalNow.Add(time.Minute)
	f.Fuzz(func(t *testing.T, kind uint8, pos uint16, b byte, insert bool) {
		k := int(kind) % fzKinds
		tok := fzSignPortal(t, k, keyA, "key1", fzWho(k), fzPortalNow, portalIdentityLifetime)
		i := int(pos) % (len(tok) + 1)
		var altered string
		if insert {
			altered = tok[:i] + string([]byte{b}) + tok[i:]
		} else {
			if i == len(tok) || tok[i] == b {
				return
			}
			altered = tok[:i] + string([]byte{b}) + tok[i+1:]
		}
		id, gr, li := fzPortalVerifies(pubA, altered, "key1", now)
		if !id && !gr && !li {
			return
		}
		// What still verifies must say exactly what the token said: the same
		// header, claims and signature, spelled differently.
		want, got := fzSegments(tok), fzSegments(altered)
		require.NotNil(t, got, "%q verified, from %q", altered, tok)
		for s := range want {
			assert.Equal(t, want[s], got[s], "segment %d of %q differs from %q, yet it verified", s, altered, tok)
		}
		assert.Equal(t, [3]bool{k <= fzKindJob, k == fzKindGroups, k == fzKindLimit}, [3]bool{id, gr, li})
	})
}

// FuzzPortalTokenBytes checks arbitrary text never verifies as any portal token, nor panics.
func FuzzPortalTokenBytes(f *testing.F) {
	keyA, pubA, keyB, _ := fzPortalKeys()
	for kind := 0; kind < fzKinds; kind++ {
		f.Add(fzSignPortal(f, kind, keyB, "key1", "kilgore@example.com", fzPortalNow, portalIdentityLifetime))
		f.Add(fzSignPortal(f, kind, keyA, "key2", "kilgore@example.com", fzPortalNow, portalIdentityLifetime))
		f.Add(fzSignPortal(f, kind, keyA, "key1", "kilgore@example.com", fzPortalNow.Add(-time.Hour), portalIdentityLifetime))
	}
	for _, s := range []string{"", ".", "..", "a.b.c", "eyJhbGciOiJub25lIn0.eyJpc3MiOiJ2ZWxhdXgtcG9ydGFsIn0.",
		"eyJhbGciOiJFZERTQSJ9.e30.AAAA", `{"payload":"e30","signatures":[]}`, "vsk_0123_abc", "vsc_0123_abc"} {
		f.Add(s)
	}
	now := fzPortalNow.Add(time.Minute)
	f.Fuzz(func(t *testing.T, token string) {
		id, gr, li := fzPortalVerifies(pubA, token, "key1", now)
		assert.False(t, id || gr || li, "%q verified", token)
		_ = unverifiedIssuer(token)
		_ = unverifiedGroups(token)
		_ = ProviderToken(token)
		_ = tokenFresh(token, now)
	})
}

// FuzzPortalTokenKinds checks each kind of token verifies only as its own
// kind, only for its own key id, and only from key A.
func FuzzPortalTokenKinds(f *testing.F) {
	for kind := 0; kind < fzKinds; kind++ {
		f.Add(uint8(kind), "key1", "key2", "kilgore@example.com")
		f.Add(uint8(kind), "key1", "Key1", "ci-bot")
		f.Add(uint8(kind), "key1", "key1 ", "")
		f.Add(uint8(kind), "", "\"\"", "x")
	}
	keyA, pubA, _, pubB := fzPortalKeys()
	now := fzPortalNow.Add(time.Minute)
	f.Fuzz(func(t *testing.T, kind uint8, keyID, otherID, who string) {
		k := int(kind) % fzKinds
		tok := fzSignPortal(t, k, keyA, keyID, who, fzPortalNow, portalIdentityLifetime)
		got := []bool{}
		id, gr, li := fzPortalVerifies(pubA, tok, keyID, now)
		got = append(got, id, gr, li)
		for v, ok := range got {
			if v != fzVerifierFor(k) {
				assert.False(t, ok, "a token of kind %d verified with verifier %d", k, v)
			}
		}
		if otherID != keyID {
			id, gr, li = fzPortalVerifies(pubA, tok, otherID, now)
			assert.False(t, id || gr || li, "made for %q, taken for %q", keyID, otherID)
		}
		id, gr, li = fzPortalVerifies(pubB, tok, keyID, now)
		assert.False(t, id || gr || li, "key A's token verified with key B")
	})
}

// FuzzPortalTokenExpiry checks each kind of token verifies only from 60s
// before it was issued until it ends, and only when it lasts at most
// portalIdentityLifetime.
func FuzzPortalTokenExpiry(f *testing.F) {
	for kind := 0; kind < fzKinds; kind++ {
		for _, c := range [][3]int64{{300, 0, 0}, {300, 299, 999999999}, {300, 300, 0}, {301, 0, 0}, {300, -60, 0}, {300, -61, 999999999}, {300, -61, 0}, {1, 0, 0}, {1, 1, 0}} {
			f.Add(uint8(kind), c[0], c[1], c[2])
		}
	}
	keyA, pubA, _, _ := fzPortalKeys()
	f.Fuzz(func(t *testing.T, kind uint8, lifetime, delta, nanos int64) {
		if lifetime < 1 || lifetime > 1<<20 || delta < -(1<<20) || delta > 1<<20 || nanos < 0 || nanos >= int64(time.Second) {
			return
		}
		k := int(kind) % fzKinds
		tok := fzSignPortal(t, k, keyA, "key1", fzWho(k), fzPortalNow, time.Duration(lifetime)*time.Second)
		now := fzPortalNow.Add(time.Duration(delta)*time.Second + time.Duration(nanos))
		got := []bool{}
		id, gr, li := fzPortalVerifies(pubA, tok, "key1", now)
		got = append(got, id, gr, li)
		want := lifetime <= int64(portalIdentityLifetime/time.Second) && delta < lifetime && delta >= -60
		assert.Equal(t, want, got[fzVerifierFor(k)], "kind %d lasting %ds, %ds and %dns after it was issued", k, lifetime, delta, nanos)
	})
}

// TestPortalTokenSpellingIsCanonical refuses a token altered in the unused low
// bits of its last base64 character, or with whitespace anywhere in it.
func TestPortalTokenSpellingIsCanonical(t *testing.T) {
	keyA, pubA, _, _ := fzPortalKeys()
	tok := fzSignPortal(t, fzKindPerson, keyA, "key1", "kilgore@example.com", fzPortalNow, portalIdentityLifetime)
	last := tok[len(tok)-1]
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	i := strings.IndexByte(alphabet, last)
	altered := tok[:len(tok)-1] + string(alphabet[i^1])
	require.NotEqual(t, tok, altered)
	_, err := verifyPortalIdentity(pubA, altered, "key1", fzPortalNow.Add(time.Minute))
	assert.Error(t, err, "a token altered in its last character verified")
	spaced := tok[:len(tok)-10] + "\f" + tok[len(tok)-10:]
	_, err = verifyPortalIdentity(pubA, spaced, "key1", fzPortalNow.Add(time.Minute))
	assert.Error(t, err, "a token with a form feed inserted verified")
}
