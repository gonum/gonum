// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package card

import (
	"bytes"
	"hash/fnv"
	"math/rand/v2"
	"testing"
)

// TestCompress checks that compressed sketches are identical to sketches that
// were written at the lower precision.
func TestCompress(t *testing.T) {
	t.Parallel()

	for _, test := range compressTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			t.Run("32_bit", func(t *testing.T) {
				src, err := NewHyperLogLog32(test.from, fnv.New32a())
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				want, err := NewHyperLogLog32(test.to, fnv.New32a())
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				writeRandom(t, test.count, rand.New(rand.NewPCG(1, 1)), src, want)
				orig := bytes.Clone(src.register)

				var dst HyperLogLog32
				err = dst.Compress(src, test.to)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if dst.p != want.p || dst.m != want.m || !bytes.Equal(dst.register, want.register) {
					t.Error("compressed sketch does not match directly written sketch")
				}
				if !bytes.Equal(src.register, orig) {
					t.Error("source sketch was altered")
				}

				err = src.Compress(src, test.to)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if src.p != want.p || src.m != want.m || !bytes.Equal(src.register, want.register) {
					t.Error("sketch compressed in place does not match directly written sketch")
				}

				// Check that the result can be written to.
				writeRandom(t, 100, rand.New(rand.NewPCG(2, 2)), src, want)
				if !bytes.Equal(src.register, want.register) {
					t.Error("compressed sketch does not match directly written sketch after further writes")
				}
			})

			t.Run("64_bit", func(t *testing.T) {
				src, err := NewHyperLogLog64(test.from, fnv.New64a())
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				want, err := NewHyperLogLog64(test.to, fnv.New64a())
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				writeRandom(t, test.count, rand.New(rand.NewPCG(1, 1)), src, want)
				orig := bytes.Clone(src.register)

				var dst HyperLogLog64
				err = dst.Compress(src, test.to)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if dst.p != want.p || dst.m != want.m || !bytes.Equal(dst.register, want.register) {
					t.Error("compressed sketch does not match directly written sketch")
				}
				if !bytes.Equal(src.register, orig) {
					t.Error("source sketch was altered")
				}

				err = src.Compress(src, test.to)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if src.p != want.p || src.m != want.m || !bytes.Equal(src.register, want.register) {
					t.Error("sketch compressed in place does not match directly written sketch")
				}

				// Check that the result can be written to.
				writeRandom(t, 100, rand.New(rand.NewPCG(2, 2)), src, want)
				if !bytes.Equal(src.register, want.register) {
					t.Error("compressed sketch does not match directly written sketch after further writes")
				}
			})
		})
	}
}

var compressTests = []struct {
	name     string
	from, to int
	count    int
}{
	{name: "empty", from: 10, to: 4, count: 0},
	{name: "single_item", from: 16, to: 4, count: 1},
	{name: "same_precision", from: 10, to: 10, count: 1e4},
	{name: "one_step", from: 11, to: 10, count: 1e4},
	{name: "sparse", from: 16, to: 8, count: 1e3},
	{name: "dense", from: 8, to: 4, count: 1e5},
	{name: "wide_range", from: 20, to: 4, count: 1e5},
}

func TestCompressErrors(t *testing.T) {
	t.Parallel()

	for _, test := range compressErrorTests {
		t.Run(test.name, func(t *testing.T) {
			src, err := NewHyperLogLog64(8, fnv.New64a())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			err = test.dst.Compress(src, test.prec)
			if err == nil {
				t.Fatal("expected error")
			}
			if err.Error() != test.want {
				t.Errorf("Compress(src, %d) error = %q; want %q", test.prec, err, test.want)
			}
		})
	}
}

var compressErrorTests = []struct {
	name string
	dst  *HyperLogLog64
	prec int
	want string
}{
	{name: "precision_too_low", dst: &HyperLogLog64{}, prec: 3, want: "card: precision out of range"},
	{name: "negative_precision", dst: &HyperLogLog64{}, prec: -1, want: "card: precision out of range"},
	{name: "precision_above_source", dst: &HyperLogLog64{}, prec: 9, want: "card: precision out of range"},
	{name: "mismatched_hash", dst: &HyperLogLog64{hash: fnv.New64()}, prec: 4, want: "card: mismatched hash function"},
}

func TestCompressRegisters(t *testing.T) {
	t.Parallel()

	for _, test := range compressRegistersTests {
		t.Run(test.name, func(t *testing.T) {
			got := compress(test.register, test.d)
			if !bytes.Equal(got, test.want) {
				t.Errorf("compress(%v, %d) = %v; want %v", test.register, test.d, got, test.want)
			}
		})
	}
}

var compressRegistersTests = []struct {
	name     string
	register []uint8
	d        uint8
	want     []uint8
}{
	{name: "no_reduction", register: []uint8{0, 3, 1, 2}, d: 0, want: []uint8{0, 3, 1, 2}},
	{name: "one_bit", register: []uint8{0, 0, 0, 5, 2, 7, 4, 0}, d: 1, want: []uint8{0, 1, 3, 5}},
	{name: "two_bits", register: []uint8{0, 6, 1, 1, 0, 0, 0, 9}, d: 2, want: []uint8{2, 1}},
	// With q=5, a saturated register remains saturated when q becomes 8.
	{name: "saturated", register: []uint8{6, 6, 6, 6, 6, 6, 6, 6}, d: 3, want: []uint8{9}},
}
