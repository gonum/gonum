// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package card

import "math"

// The implementations here are based on the algorithms in "New cardinality
// estimation algorithms for HyperLogLog sketches", arXiv:1702.01284. Section,
// equation and algorithm numbers refer to that paper.

// multiplicity returns the number of times each value in [0, q+1] is present
// in register. This is algorithm 4.
func multiplicity(register []uint8, q uint8) []float64 {
	c := make([]float64, int(q)+2)
	for _, r := range register {
		c[r]++
	}
	return c
}

// countML returns the maximum likelihood estimate of the cardinality of the
// set recorded by a sketch with the register value multiplicities in c. This
// is algorithm 8.
func countML(c []float64) float64 {
	var m float64
	for _, n := range c {
		m += n
	}
	q := len(c) - 2
	if c[0] == m {
		return 0
	}
	if c[q+1] == m {
		return math.Inf(1)
	}

	// Limits of the non-zero multiplicities, restricted to [1, q].
	lo := 1
	for lo < q && c[lo] == 0 {
		lo++
	}
	hi := q
	for hi > lo && c[hi] == 0 && c[q+1] == 0 {
		hi--
	}

	// The estimate is m times the root of the increasing concave function
	//
	//  f(x) = a*x + \sum_{k=1}^q c_k*h(x/2^k) + c_{q+1}*h(x/2^q) - (m-c_0)
	//
	// where h(x) = 1 - x/(e^x-1).
	var z float64
	for k := hi; k >= lo; k-- {
		z = z/2 + c[k]
	}
	z = math.Ldexp(z, -lo)
	a := z + c[0]
	b := z + math.Ldexp(c[q+1], -q)
	target := m - c[0]

	// Start from a lower bound for the root.
	var x float64
	if b <= 1.5*a {
		x = target / (0.5*b + a) // Equation 47.
	} else {
		x = target / b * math.Log1p(b/a) // Equation 46.
	}

	// Find the root by the secant method. The previous point is
	// initially x=0, where the sum in f is zero.
	tol := relTol / math.Sqrt(m)
	var prev float64
	for dx := x; dx > x*tol; {
		// Obtain h(x/2^k) for successively smaller k.
		_, exp := math.Frexp(x)
		k := max(hi, exp+1)
		t := math.Ldexp(x, -k-1) // t is x/2^{k+1} and is in [0, 1/4].
		h := smallH(t)
		for ; k > hi; k-- {
			h = doubleH(t, h)
			t *= 2
		}
		g := (c[hi] + c[q+1]) * h
		for ; k > lo; k-- {
			h = doubleH(t, h)
			t *= 2
			g += c[k-1] * h
		}
		g += x * a

		if g <= prev || target < g {
			// No further progress can be made at this precision.
			break
		}
		dx *= (target - g) / (g - prev)
		x += dx
		prev = g
	}
	return m * x
}

// relTol is the convergence tolerance for maximum likelihood estimates
// relative to the statistical error of a sketch, 1/√m. It is ε in section 4.3.
const relTol = 1e-2

// smallH returns h(2t) for t in [0, 1/4] by Taylor series approximation. This
// is equation 58.
func smallH(t float64) float64 {
	t2 := t * t
	return t - t2/3 + t2*t2*(1./45-t2/472.5)
}

// doubleH returns h(4t) given h2t, the value of h(2t). This is equation 56.
func doubleH(t, h2t float64) float64 {
	return (t + h2t*(1-h2t)) / (t + (1 - h2t))
}
