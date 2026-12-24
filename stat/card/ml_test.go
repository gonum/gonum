// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package card

import (
	"encoding/binary"
	"hash/fnv"
	"io"
	"math"
	"math/rand/v2"
	"testing"

	"gonum.org/v1/gonum/floats/scalar"
)

func TestCountML(t *testing.T) {
	t.Parallel()

	for _, test := range countMLTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			c, err := test.counter(test.prec)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			writeRandom(t, test.count, rand.New(rand.NewPCG(1, 1)), c)

			// Allow four standard errors, and half an item for small counts.
			tol := 4 * 1.04 / math.Sqrt(math.Ldexp(1, test.prec))
			got := c.CountML()
			want := float64(test.count)
			if !scalar.EqualWithinAbsOrRel(got, want, 0.5, tol) {
				t.Errorf("CountML() = %v; want %v (relative tolerance %v)", got, want, tol)
			}
		})
	}
}

var countMLTests = []struct {
	name    string
	prec    int
	count   int
	counter func(prec int) (mlCounter, error)
}{
	{name: "32_bit_empty", prec: 10, count: 0, counter: newML32},
	{name: "64_bit_empty", prec: 10, count: 0, counter: newML64},
	{name: "32_bit_single_item", prec: 14, count: 1, counter: newML32},
	{name: "64_bit_single_item", prec: 14, count: 1, counter: newML64},
	{name: "32_bit_minimum_precision", prec: 4, count: 1e3, counter: newML32},
	{name: "64_bit_minimum_precision", prec: 4, count: 1e3, counter: newML64},
	{name: "32_bit_sparse", prec: 14, count: 1e3, counter: newML32},
	{name: "64_bit_sparse", prec: 14, count: 1e3, counter: newML64},
	{name: "32_bit_linear_counting_transition", prec: 12, count: 5 << 11, counter: newML32},
	{name: "64_bit_linear_counting_transition", prec: 12, count: 5 << 11, counter: newML64},
	{name: "32_bit_dense", prec: 12, count: 1e6, counter: newML32},
	{name: "64_bit_dense", prec: 12, count: 1e6, counter: newML64},
	{name: "32_bit_high_precision", prec: 20, count: 1e6, counter: newML32},
	{name: "64_bit_high_precision", prec: 20, count: 1e6, counter: newML64},
	{name: "32_bit_narrow_registers", prec: 24, count: 1e5, counter: newML32},
}

func newML32(prec int) (mlCounter, error) { return NewHyperLogLog32(prec, fnv.New32a()) }

func newML64(prec int) (mlCounter, error) { return NewHyperLogLog64(prec, fnv.New64a()) }

type mlCounter interface {
	counter
	CountML() float64
}

// TestCountMLRoot checks estimates against the root of the derivative of the
// log-likelihood, equation 41, found by bisection.
func TestCountMLRoot(t *testing.T) {
	t.Parallel()

	for _, test := range countMLRootTests {
		t.Run(test.name, func(t *testing.T) {
			q := len(test.c) - 2
			var m float64
			for _, n := range test.c {
				m += n
			}
			f := func(x float64) float64 {
				s := x * test.c[0]
				for k := 1; k <= q+1; k++ {
					u := math.Ldexp(x, -min(k, q))
					if k <= q {
						s += test.c[k] * u
					}
					s -= test.c[k] * u / math.Expm1(u)
				}
				return s
			}
			lo, hi := 1e-10, 1e10
			for range 200 {
				mid := (lo + hi) / 2
				if f(mid) < 0 {
					lo = mid
				} else {
					hi = mid
				}
			}

			got := countML(test.c)
			want := m * lo
			tol := relTol / math.Sqrt(m)
			if !scalar.EqualWithinRel(got, want, tol) {
				t.Errorf("countML(%v) = %v; want %v", test.c, got, want)
			}
		})
	}
}

var countMLRootTests = []struct {
	name string
	c    []float64
}{
	{name: "linear_counting", c: []float64{6, 10, 0}},
	{name: "single_value", c: []float64{0, 0, 0, 16, 0, 0}},
	{name: "single_low_value", c: []float64{0, 16, 0, 0}},
	{name: "highest_unsaturated_value", c: []float64{0, 0, 0, 0, 16, 0}},
	{name: "spread", c: []float64{1, 2, 5, 4, 2, 1, 1}},
	{name: "gap", c: []float64{8, 0, 0, 4, 0, 4, 0, 0}},
	{name: "only_empty_and_saturated", c: []float64{8, 0, 0, 0, 8}},
	{name: "mostly_saturated", c: []float64{0, 0, 0, 1, 15}},
	{name: "nearly_empty", c: []float64{1023, 1, 0, 0, 0, 0}},
}

func TestCountMLSaturated(t *testing.T) {
	t.Parallel()

	got := countML([]float64{0, 0, 0, 16})
	if !math.IsInf(got, 1) {
		t.Errorf("countML for saturated sketch = %v; want +Inf", got)
	}
}

func BenchmarkCountML(b *testing.B) {
	h, err := NewHyperLogLog64(14, fnv.New64a())
	if err != nil {
		b.Fatalf("unexpected error: %v", err)
	}
	writeRandom(b, 1e6, rand.New(rand.NewPCG(1, 1)), h)
	for b.Loop() {
		h.CountML()
	}
}

// writeRandom writes n random items to each of the dst writers.
func writeRandom(t testing.TB, n int, rnd *rand.Rand, dst ...io.Writer) {
	t.Helper()
	var buf [16]byte
	for range n {
		binary.LittleEndian.PutUint64(buf[:8], rnd.Uint64())
		binary.LittleEndian.PutUint64(buf[8:], rnd.Uint64())
		for _, w := range dst {
			_, err := w.Write(buf[:])
			if err != nil {
				t.Fatalf("unexpected error writing item: %v", err)
			}
		}
	}
}
