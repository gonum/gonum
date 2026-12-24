// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package card

import (
	"errors"
	"fmt"
	"math"

	"gonum.org/v1/gonum/optimize"
)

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

// coCountML returns the joint maximum likelihood estimates of the
// cardinalities of the set differences a∖b and b∖a, and of the intersection
// a∩b, given the registers of two sketches with the same precision. This is
// algorithm 9.
func coCountML(a, b []uint8, q uint8) (aOnly, bOnly, both float64, err error) {
	c := newCoMultiplicity(a, b, q)
	m := float64(len(a))

	na := countML(sum(c.aLess, c.equal, c.aMore))
	nb := countML(sum(c.bLess, c.equal, c.bMore))
	if math.IsInf(na, 1) || math.IsInf(nb, 1) {
		return 0, 0, 0, errors.New("card: sketch is saturated")
	}
	if c.aLess[0]+c.equal[0]+c.bLess[0] == m {
		// No register has been set by both, so the sets are disjoint.
		return na, nb, 0, nil
	}
	union := countML(sum(c.aMore, c.equal, c.bMore))

	// Optimize over the logs of the cardinalities to keep them positive,
	// starting from the inclusion-exclusion estimates. Algorithm 9 only
	// requires that these are at least one, but the likelihood is almost
	// flat in the log of a cardinality that is far below the resolution of
	// the sketches, and the optimizer can stop there when the maximum is
	// elsewhere. So limit each start to the range that can be resolved from
	// the sketches that hold the set.
	start := func(n, limit float64) float64 {
		return math.Log(min(max(n, limit/math.Sqrt(m)), limit))
	}
	x0 := []float64{
		start(union-nb, na),
		start(union-na, nb),
		start(na+nb-union, min(na, nb)),
	}
	l := newCoLikelihood(c, m)
	p := optimize.Problem{Func: l.negLog, Grad: l.negLogGrad}

	// The curvature of the log-likelihood is at most of order m, so a
	// step along a gradient smaller than minGrad changes the value by less
	// than its rounding error, and line searches fail.
	const eps = 0x1p-52
	minGrad := 2 * math.Sqrt(2*m*eps*math.Abs(l.negLog(x0)))
	settings := &optimize.Settings{
		GradientThreshold: max(gradTol, minGrad),
		// Stop when the improvement in the log-likelihood is not
		// statistically meaningful. The step size used by algorithm 9
		// is not a reliable criterion when one set is much larger
		// than the others. The likelihood can also have plateaus in that
		// case, so allow many iterations without improvement.
		Converger: &optimize.FunctionConverge{Absolute: 1e-4, Iterations: 20},
	}
	r, err := optimize.Minimize(p, x0, settings, &optimize.BFGS{Linesearcher: &optimize.MoreThuente{}})
	if err != nil {
		return 0, 0, 0, fmt.Errorf("card: failed to maximize likelihood: %w", err)
	}
	return math.Exp(r.X[0]), math.Exp(r.X[1]), math.Exp(r.X[2]), nil
}

// coMultiplicity holds the number of times each value in [0, q+1] is present
// in the registers of the sketches a and b, partitioned by how the register
// compares with the corresponding register in the other sketch. This is
// equation 71.
type coMultiplicity struct {
	aLess, aMore []float64 // Values in a where a < b, and a > b.
	bLess, bMore []float64 // Values in b where b < a, and b > a.
	equal        []float64 // Values where a = b.
}

func newCoMultiplicity(a, b []uint8, q uint8) coMultiplicity {
	n := int(q) + 2
	c := coMultiplicity{
		aLess: make([]float64, n), aMore: make([]float64, n),
		bLess: make([]float64, n), bMore: make([]float64, n),
		equal: make([]float64, n),
	}
	for i, ra := range a {
		rb := b[i]
		switch {
		case ra < rb:
			c.aLess[ra]++
			c.bMore[rb]++
		case ra > rb:
			c.aMore[ra]++
			c.bLess[rb]++
		default:
			c.equal[ra]++
		}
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

// sum returns the element-wise sum of a, b and c.
func sum(a, b, c []float64) []float64 {
	s := make([]float64, len(a))
	for i := range s {
		s[i] = a[i] + b[i] + c[i]
	}
	return s
}

// coLikelihood is the joint likelihood of the cardinalities of a∖b, b∖a and
// a∩b under the Poisson model. The parameters are the logs of the
// cardinalities, in that order.
type coLikelihood struct {
	coMultiplicity
	m float64

	// rate holds the coefficients of the cardinalities in the
	// linear terms of the negative log-likelihood.
	rate [3]float64
}

func newCoLikelihood(c coMultiplicity, m float64) *coLikelihood {
	l := coLikelihood{coMultiplicity: c, m: m}
	for k := range len(c.equal) - 1 {
		w := math.Ldexp(1/m, -k)
		l.rate[0] += w * (c.aLess[k] + c.equal[k] + c.aMore[k])
		l.rate[1] += w * (c.bLess[k] + c.equal[k] + c.bMore[k])
		l.rate[2] += w * (c.aLess[k] + c.equal[k] + c.bLess[k])
	}
	return &l
}

// negLog returns the negative log-likelihood at phi. This is equation 72.
func (l *coLikelihood) negLog(phi []float64) float64 {
	var f float64
	for i, v := range phi {
		f += l.rate[i] * math.Exp(v)
	}
	for k := 1; k < len(l.equal); k++ {
		a, b, x := l.terms(phi, k)
		f -= mulLog(l.aLess[k], x.z+x.y*a.z)
		f -= mulLog(l.bLess[k], x.z+x.y*b.z)
		f -= mulLog(l.aMore[k], a.z)
		f -= mulLog(l.bMore[k], b.z)
		f -= mulLog(l.equal[k], x.z+x.y*a.z*b.z)
	}
	return f
}

// mulLog returns n*log(v), or zero if n is zero.
func mulLog(n, v float64) float64 {
	if n == 0 {
		return 0
	}
	return n * math.Log(v)
}

// negLogGrad places the gradient of negLog at phi into dst. This is
// equation 75.
func (l *coLikelihood) negLogGrad(dst, phi []float64) {
	for i, v := range phi {
		dst[i] = l.rate[i] * math.Exp(v)
	}
	for k := 1; k < len(l.equal); k++ {
		a, b, x := l.terms(phi, k)
		if n := l.aLess[k]; n != 0 {
			n /= x.z + x.y*a.z
			dst[0] -= n * x.y * a.xy
			dst[2] -= n * x.xy * a.y
		}
		if n := l.bLess[k]; n != 0 {
			n /= x.z + x.y*b.z
			dst[1] -= n * x.y * b.xy
			dst[2] -= n * x.xy * b.y
		}
		if n := l.aMore[k]; n != 0 {
			dst[0] -= n * a.xy / a.z
		}
		if n := l.bMore[k]; n != 0 {
			dst[1] -= n * b.xy / b.z
		}
		if n := l.equal[k]; n != 0 {
			n /= x.z + x.y*a.z*b.z
			dst[0] -= n * x.y * a.xy * b.z
			dst[1] -= n * x.y * a.z * b.xy
			dst[2] -= n * x.xy * (a.y + a.z*b.y)
		}
	}
}

// terms returns the terms for a∖b, b∖a and a∩b for the register value k.
func (l *coLikelihood) terms(phi []float64, k int) (a, b, x term) {
	q := len(l.equal) - 2
	w := math.Ldexp(1/l.m, -min(k, q))
	return newTerm(w * math.Exp(phi[0])), newTerm(w * math.Exp(phi[1])), newTerm(w * math.Exp(phi[2]))
}

// term holds the expressions in equation 73 for a value x.
type term struct {
	y  float64 // y is e^-x.
	z  float64 // z is 1-e^-x.
	xy float64 // xy is x*e^-x.
}

func newTerm(x float64) term {
	var t term
	if x < math.Ln2 {
		t.z = -math.Expm1(-x)
		t.y = 1 - t.z
	} else {
		t.y = math.Exp(-x)
		t.z = 1 - t.y
	}
	if t.y != 0 { // Avoid Inf*0.
		t.xy = x * t.y
	}
	return t
}

// gradTol is the convergence tolerance for the gradient of the log-likelihood
// with respect to the logs of the cardinalities.
const gradTol = 1e-3
