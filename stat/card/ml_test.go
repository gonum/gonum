// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package card

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"io"
	"math"
	"math/rand/v2"
	"testing"

	"gonum.org/v1/gonum/diff/fd"
	"gonum.org/v1/gonum/floats"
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

func TestCoCountML(t *testing.T) {
	t.Parallel()

	for _, test := range coCountMLTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			a, b, coCount := test.counters(t, test.prec)
			rnd := rand.New(rand.NewPCG(1, 1))
			writeRandom(t, test.aOnly, rnd, a)
			writeRandom(t, test.bOnly, rnd, b)
			writeRandom(t, test.both, rnd, a, b)

			aOnly, bOnly, both, err := coCount()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// The error in all the estimates depends on the size of the
			// union, so allow four standard errors for that and half an
			// item for small counts.
			union := float64(test.aOnly + test.bOnly + test.both)
			tol := max(0.5, union*4*1.04/math.Sqrt(math.Ldexp(1, test.prec)))
			for _, r := range []struct {
				name string
				got  float64
				want int
			}{
				{name: "a_only", got: aOnly, want: test.aOnly},
				{name: "b_only", got: bOnly, want: test.bOnly},
				{name: "both", got: both, want: test.both},
			} {
				if !scalar.EqualWithinAbs(r.got, float64(r.want), tol) {
					t.Errorf("CoCountML() %s = %v; want %v (tolerance %v)", r.name, r.got, r.want, tol)
				}
			}
		})
	}
}

var coCountMLTests = []struct {
	name               string
	prec               int
	aOnly, bOnly, both int
	counters           func(t *testing.T, prec int) (a, b io.Writer, coCount func() (aOnly, bOnly, both float64, err error))
}{
	{name: "32_bit_both_empty", prec: 10, counters: coCounters32},
	{name: "64_bit_both_empty", prec: 10, counters: coCounters64},
	{name: "32_bit_one_empty", prec: 10, aOnly: 1e4, counters: coCounters32},
	{name: "64_bit_one_empty", prec: 10, aOnly: 1e4, counters: coCounters64},
	{name: "32_bit_single_shared_item", prec: 14, both: 1, counters: coCounters32},
	{name: "64_bit_single_shared_item", prec: 14, both: 1, counters: coCounters64},
	{name: "32_bit_identical_sets", prec: 12, both: 1e5, counters: coCounters32},
	{name: "64_bit_identical_sets", prec: 12, both: 1e5, counters: coCounters64},
	{name: "32_bit_disjoint_sets", prec: 12, aOnly: 1e5, bOnly: 1e5, counters: coCounters32},
	{name: "64_bit_disjoint_sets", prec: 12, aOnly: 1e5, bOnly: 1e5, counters: coCounters64},
	{name: "32_bit_subset", prec: 12, aOnly: 1e5, both: 1e5, counters: coCounters32},
	{name: "64_bit_subset", prec: 12, aOnly: 1e5, both: 1e5, counters: coCounters64},
	{name: "32_bit_equal_parts", prec: 14, aOnly: 1e5, bOnly: 1e5, both: 1e5, counters: coCounters32},
	{name: "64_bit_equal_parts", prec: 14, aOnly: 1e5, bOnly: 1e5, both: 1e5, counters: coCounters64},
	{name: "32_bit_unequal_parts", prec: 14, aOnly: 3e5, bOnly: 1e4, both: 5e4, counters: coCounters32},
	{name: "64_bit_unequal_parts", prec: 14, aOnly: 3e5, bOnly: 1e4, both: 5e4, counters: coCounters64},
	{name: "32_bit_sparse", prec: 14, aOnly: 200, bOnly: 300, both: 100, counters: coCounters32},
	{name: "64_bit_sparse", prec: 14, aOnly: 200, bOnly: 300, both: 100, counters: coCounters64},
	{name: "32_bit_minimum_precision", prec: 4, aOnly: 1e3, bOnly: 1e3, both: 1e3, counters: coCounters32},
	{name: "64_bit_minimum_precision", prec: 4, aOnly: 1e3, bOnly: 1e3, both: 1e3, counters: coCounters64},
}

func coCounters32(t *testing.T, prec int) (a, b io.Writer, coCount func() (aOnly, bOnly, both float64, err error)) {
	t.Helper()
	ha, err := NewHyperLogLog32(prec, fnv.New32a())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hb, err := NewHyperLogLog32(prec, fnv.New32a())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return ha, hb, func() (aOnly, bOnly, both float64, err error) { return ha.CoCountML(hb) }
}

func coCounters64(t *testing.T, prec int) (a, b io.Writer, coCount func() (aOnly, bOnly, both float64, err error)) {
	t.Helper()
	ha, err := NewHyperLogLog64(prec, fnv.New64a())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hb, err := NewHyperLogLog64(prec, fnv.New64a())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return ha, hb, func() (aOnly, bOnly, both float64, err error) { return ha.CoCountML(hb) }
}

func TestCoCountMLErrors(t *testing.T) {
	t.Parallel()

	for _, test := range coCountMLErrorTests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, err := test.a.CoCountML(test.b)
			if err == nil {
				t.Fatal("expected error")
			}
			if err.Error() != test.want {
				t.Errorf("CoCountML() error = %q; want %q", err, test.want)
			}
		})
	}
}

var coCountMLErrorTests = []struct {
	name string
	a, b *HyperLogLog64
	want string
}{
	{
		name: "mismatched_precision",
		a:    &HyperLogLog64{p: 4, hash: fnv.New64a(), register: make([]uint8, 16)},
		b:    &HyperLogLog64{p: 5, hash: fnv.New64a(), register: make([]uint8, 32)},
		want: "card: mismatched precision",
	},
	{
		name: "mismatched_hash",
		a:    &HyperLogLog64{p: 4, hash: fnv.New64a(), register: make([]uint8, 16)},
		b:    &HyperLogLog64{p: 4, hash: fnv.New64(), register: make([]uint8, 16)},
		want: "card: mismatched hash function",
	},
	{
		name: "saturated",
		a:    &HyperLogLog64{p: 4, hash: fnv.New64a(), register: bytes.Repeat([]uint8{61}, 16)},
		b:    &HyperLogLog64{p: 4, hash: fnv.New64a(), register: make([]uint8, 16)},
		want: "card: sketch is saturated",
	},
}

// TestCoCountMLMaximum checks that the likelihood of the estimates is no lower
// than the likelihood of the true cardinalities. Failure to do this shows that
// the optimizer has stopped before reaching the maximum.
func TestCoCountMLMaximum(t *testing.T) {
	t.Parallel()

	for _, test := range coCountMLMaximumTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			m := 1 << test.prec
			q := uint8(w64 - test.prec)
			rnd := rand.New(rand.NewPCG(1, 1))
			for i := range 50 {
				a := randomRegister(rnd, m, q, test.aOnly)
				b := randomRegister(rnd, m, q, test.bOnly)
				for j, r := range randomRegister(rnd, m, q, test.both) {
					a[j] = max(a[j], r)
					b[j] = max(b[j], r)
				}

				aOnly, bOnly, both, err := coCountML(a, b, q)
				if err != nil {
					t.Fatalf("unexpected error for trial %d: %v", i, err)
				}
				l := newCoLikelihood(newCoMultiplicity(a, b, q), float64(m))
				got := l.negLog([]float64{math.Log(aOnly), math.Log(bOnly), math.Log(both)})
				limit := l.negLog([]float64{math.Log(test.aOnly), math.Log(test.bOnly), math.Log(test.both)})
				if got > limit+0.01 {
					t.Errorf("negative log-likelihood for trial %d = %v; want at most %v", i, got, limit)
				}
			}
		})
	}
}

var coCountMLMaximumTests = []struct {
	name               string
	prec               int
	aOnly, bOnly, both float64
}{
	{name: "equal_parts", prec: 10, aOnly: 1e5, bOnly: 1e5, both: 1e5},
	{name: "equal_parts_low_precision", prec: 4, aOnly: 1e5, bOnly: 1e5, both: 1e5},
	{name: "small_intersection", prec: 12, aOnly: 1e5, bOnly: 1e5, both: 3e3},
	{name: "one_large_difference", prec: 12, aOnly: 1e9, bOnly: 1e5, both: 1e5},
	{name: "other_large_difference", prec: 12, aOnly: 1e5, bOnly: 1e9, both: 1e5},
	{name: "small_difference", prec: 12, aOnly: 1e9, bOnly: 10, both: 1e5},
	{name: "very_large", prec: 12, aOnly: 1e13, bOnly: 1e13, both: 1e12},
	{name: "sparse", prec: 14, aOnly: 100, bOnly: 100, both: 100},
}

// randomRegister returns the m registers of a sketch holding a number of items
// that is Poisson distributed with mean n.
func randomRegister(rnd *rand.Rand, m int, q uint8, n float64) []uint8 {
	register := make([]uint8, m)
	for i := range register {
		// Invert P(K<=k) = exp(-n/(m*2^k)).
		k := math.Ceil(math.Log2(n / (float64(m) * rnd.ExpFloat64())))
		register[i] = uint8(min(max(k, 0), float64(q)+1))
	}
	return register
}

func TestCoLikelihoodGradient(t *testing.T) {
	t.Parallel()

	const (
		prec = 6
		m    = 1 << prec
		q    = 6
	)
	rnd := rand.New(rand.NewPCG(1, 1))
	a := randomRegister(rnd, m, q, 1e3)
	b := randomRegister(rnd, m, q, 2e3)
	for i, r := range randomRegister(rnd, m, q, 1e3) {
		a[i] = max(a[i], r)
		b[i] = max(b[i], r)
	}
	l := newCoLikelihood(newCoMultiplicity(a, b, q), m)
	for _, phi := range [][]float64{
		{7, 7, 7},
		{0, 7, 3},
		{7, 0, 3},
		{3, 5, 9},
		{9, 9, 0},
	} {
		got := make([]float64, 3)
		l.negLogGrad(got, phi)
		want := fd.Gradient(nil, l.negLog, phi, &fd.Settings{Formula: fd.Central})
		if !floats.EqualApprox(got, want, 1e-5) {
			t.Errorf("negLogGrad(%v) = %v; want %v", phi, got, want)
		}
	}
}

func BenchmarkCoCountML(b *testing.B) {
	const (
		prec = 14
		m    = 1 << prec
		q    = w64 - prec
	)
	rnd := rand.New(rand.NewPCG(1, 1))
	r0 := randomRegister(rnd, m, q, 1e6)
	r1 := randomRegister(rnd, m, q, 1e6)
	for i, r := range randomRegister(rnd, m, q, 1e6) {
		r0[i] = max(r0[i], r)
		r1[i] = max(r1[i], r)
	}
	for b.Loop() {
		_, _, _, err := coCountML(r0, r1, q)
		if err != nil {
			b.Fatalf("unexpected error: %v", err)
		}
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
