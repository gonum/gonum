// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package card

import (
	"hash"
	"hash/fnv"
	"testing"
)

var newPrecisionTests = []struct {
	name    string
	new     func(prec int) error
	prec    int
	wantErr bool
}{
	{name: "32_bit_below_minimum", new: newErr32, prec: 3, wantErr: true},
	{name: "64_bit_below_minimum", new: newErr64, prec: 3, wantErr: true},
	{name: "32_bit_minimum", new: newErr32, prec: 4},
	{name: "64_bit_minimum", new: newErr64, prec: 4},
	{name: "32_bit_hash_width", new: newErr32, prec: 32, wantErr: true},
	{name: "64_bit_hash_width", new: newErr64, prec: 64, wantErr: true},
}

func newErr32(prec int) error {
	_, err := NewHyperLogLog32(prec, fnv.New32a())
	return err
}

func newErr64(prec int) error {
	_, err := NewHyperLogLog64(prec, fnv.New64a())
	return err
}

func TestNewPrecision(t *testing.T) {
	t.Parallel()

	for _, test := range newPrecisionTests {
		t.Run(test.name, func(t *testing.T) {
			err := test.new(test.prec)
			if (err != nil) != test.wantErr {
				t.Errorf("error for precision %d = %v; want error: %t", test.prec, err, test.wantErr)
			}
		})
	}
}

// unionHashTests hold FNV variants, with the empty string for an unset hash.
var unionHashTests = []struct {
	name      string
	dst, a, b string
	wantErr   bool
}{
	{name: "all_match", dst: "1a", a: "1a", b: "1a"},
	{name: "receiver_unset", dst: "", a: "1a", b: "1a"},
	{name: "receiver_differs", dst: "1", a: "1a", b: "1a", wantErr: true},
	{name: "arguments_differ_receiver_unset", dst: "", a: "1", b: "1a", wantErr: true},
	{name: "arguments_differ_receiver_matches_a", dst: "1", a: "1", b: "1a", wantErr: true},
	{name: "arguments_differ_receiver_matches_b", dst: "1a", a: "1", b: "1a", wantErr: true},
}

func TestUnionHash(t *testing.T) {
	t.Parallel()

	for _, test := range unionHashTests {
		t.Run(test.name, func(t *testing.T) {
			t.Run("32_bit", func(t *testing.T) {
				hashes := map[string]hash.Hash32{"1": fnv.New32(), "1a": fnv.New32a()}
				a := &HyperLogLog32{p: 4, m: 16, hash: hashes[test.a], register: make([]uint8, 16)}
				b := &HyperLogLog32{p: 4, m: 16, hash: hashes[test.b], register: make([]uint8, 16)}
				dst := &HyperLogLog32{hash: hashes[test.dst]}
				err := dst.Union(a, b)
				if (err != nil) != test.wantErr {
					t.Errorf("Union() error = %v; want error: %t", err, test.wantErr)
				}
			})
			t.Run("64_bit", func(t *testing.T) {
				hashes := map[string]hash.Hash64{"1": fnv.New64(), "1a": fnv.New64a()}
				a := &HyperLogLog64{p: 4, m: 16, hash: hashes[test.a], register: make([]uint8, 16)}
				b := &HyperLogLog64{p: 4, m: 16, hash: hashes[test.b], register: make([]uint8, 16)}
				dst := &HyperLogLog64{hash: hashes[test.dst]}
				err := dst.Union(a, b)
				if (err != nil) != test.wantErr {
					t.Errorf("Union() error = %v; want error: %t", err, test.wantErr)
				}
			})
		})
	}
}

func TestSetHash(t *testing.T) {
	t.Parallel()

	t.Run("32_bit", func(t *testing.T) {
		var h HyperLogLog32
		first := fnv.New32a()
		err := h.SetHash(first)
		if err != nil {
			t.Errorf("unexpected error setting unset hash: %v", err)
		}
		err = h.SetHash(fnv.New32())
		if err == nil {
			t.Error("expected error setting hash that is already set")
		}
		if h.hash != first {
			t.Error("hash is not the first hash set")
		}
	})

	t.Run("64_bit", func(t *testing.T) {
		var h HyperLogLog64
		first := fnv.New64a()
		err := h.SetHash(first)
		if err != nil {
			t.Errorf("unexpected error setting unset hash: %v", err)
		}
		err = h.SetHash(fnv.New64())
		if err == nil {
			t.Error("expected error setting hash that is already set")
		}
		if h.hash != first {
			t.Error("hash is not the first hash set")
		}
	})
}
