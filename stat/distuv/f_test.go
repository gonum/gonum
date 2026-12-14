// Copyright ©2017 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package distuv

import (
	"math"
	"math/rand/v2"
	"sort"
	"testing"

	"gonum.org/v1/gonum/floats/scalar"
)

func TestFProb(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		x, d1, d2, want float64
	}{
		// Values calculated with scipy.stats.f
		{0.0001, 4, 6, 0.00053315559110558126},
		{0.1, 1, 1, 0.91507658371794609},
		{0.5, 11, 7, 0.66644660411410883},
		{0.9, 20, 15, 0.88293424959522437},
		{1, 1, 1, 0.15915494309189535},
		{2, 15, 12, 0.16611971273429088},
		{5, 4, 8, 0.013599775603702537},
		{10, 12, 9, 0.00032922887567957289},
		{100, 7, 7, 6.08037637806889e-08},
		{1000, 2, 1, 1.1171959870312232e-05},
	} {
		pdf := F{test.d1, test.d2, nil}.Prob(test.x)
		if !scalar.EqualWithinAbsOrRel(pdf, test.want, 1e-10, 1e-10) {
			t.Errorf("Prob mismatch, x = %v, d1 = %v, d2 = %v. Got %v, want %v", test.x, test.d1, test.d2, pdf, test.want)
		}
	}
}

func TestFCDF(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		x, d1, d2, want float64
	}{
		// Values calculated with scipy.stats.f
		{0.0001, 4, 6, 2.6660741629519019e-08},
		{0.1, 1, 1, 0.19498222904213672},
		{0.5, 11, 7, 0.14625028471336987},
		{0.9, 20, 15, 0.40567939897287852},
		{1, 1, 1, 0.50000000000000011},
		{2, 15, 12, 0.8839384428956264},
		{5, 4, 8, 0.97429642410900219},
		{10, 12, 9, 0.99915733385467187},
		{100, 7, 7, 0.99999823560259171},
		{1000, 2, 1, 0.97764490829950534},
	} {
		cdf := F{test.d1, test.d2, nil}.CDF(test.x)
		if !scalar.EqualWithinAbsOrRel(cdf, test.want, 1e-10, 1e-10) {
			t.Errorf("CDF mismatch, x = %v, d1 = %v, d2 = %v. Got %v, want %v", test.x, test.d1, test.d2, cdf, test.want)
		}
	}
}

func TestF(t *testing.T) {
	t.Parallel()
	src := rand.New(rand.NewPCG(1, 1))
	for i, f := range []F{
		{13, 16, src},
		{42, 31, src},
		{77, 92, src},
	} {
		testF(t, f, i)
	}
}

func testF(t *testing.T, f F, i int) {
	const (
		tol  = 1e-2
		n    = 1e6
		bins = 50
	)
	x := make([]float64, n)
	generateSamples(x, f)
	sort.Float64s(x)

	testRandLogProbContinuous(t, i, 0, x, f, tol, bins)
	checkProbContinuous(t, i, x, 0, math.Inf(1), f, 1e-4)
	checkMean(t, i, x, f, tol)
	checkVarAndStd(t, i, x, f, tol)
	checkExKurtosis(t, i, x, f, 2e-1)
	checkSkewness(t, i, x, f, 5e-2)
	checkQuantileCDFSurvival(t, i, x, f, 5e-3)
	checkMode(t, i, x, f, 2e-2, 1e-1)

	if f.NumParameters() != 2 {
		t.Errorf("Wrong number of parameters. Got %v, want 2", f.NumParameters())
	}
}

func TestFUndefined(t *testing.T) {
	t.Parallel()
	for _, d1 := range []float64{1, 100} {
		for _, d2 := range []float64{4, 8} {
			f := F{d1, d2, nil}
			exKurt := f.ExKurtosis()
			if !math.IsNaN(exKurt) {
				t.Errorf("Expected NaN excess kurtosis for D1 = %g and D2 = %g, got %v", d1, d2, exKurt)
			}
		}
	}
	for _, d1 := range []float64{1, 100} {
		for _, d2 := range []float64{1, 2} {
			f := F{d1, d2, nil}
			mean := f.Mean()
			if !math.IsNaN(mean) {
				t.Errorf("Expected NaN mean for D1 = %g and D2 = %g, got %v", d1, d2, mean)
			}
		}
	}
	for _, d1 := range []float64{1, 2} {
		for _, d2 := range []float64{1, 100} {
			f := F{d1, d2, nil}
			mode := f.Mode()
			if !math.IsNaN(mode) {
				t.Errorf("Expected NaN mode for D1 = %g and D2 = %g, got %v", d1, d2, mode)
			}
		}
	}
	for _, d1 := range []float64{1, 100} {
		for _, d2 := range []float64{3, 6} {
			f := F{d1, d2, nil}
			skewness := f.Skewness()
			if !math.IsNaN(skewness) {
				t.Errorf("Expected NaN skewness for D1 = %g and D2 = %g, got %v", d1, d2, skewness)
			}
		}
	}
	for _, d1 := range []float64{1, 100} {
		for _, d2 := range []float64{2, 4} {
			f := F{d1, d2, nil}
			variance := f.Variance()
			if !math.IsNaN(variance) {
				t.Errorf("Expected NaN variance for D1 = %g and D2 = %g, got %v", d1, d2, variance)
			}
			stdDev := f.StdDev()
			if !math.IsNaN(stdDev) {
				t.Errorf("Expected NaN standard deviation for D1 = %g and D2 = %g, got %v", d1, d2, variance)
			}
		}
	}
}

func TestFSurvival(t *testing.T) {
	t.Parallel()
	// Reference values from mpmath at 40 digits. Far in the upper tail one
	// minus the CDF keeps no digits below the spacing of floats near 1.
	for _, test := range []struct {
		d1, d2, x, want float64
	}{
		{d1: 3, d2: 7, x: 1e5, want: 1.4285695505804221e-16},
		{d1: 3, d2: 7, x: 1e3, want: 1.4158089705381286e-9},
		{d1: 2, d2: 5, x: 50, want: 0.00049482514792742037},
		{d1: 4, d2: 10, x: 10, want: 0.0016},
		{d1: 3, d2: 7, x: 1, want: 0.44707961346848356},
		{d1: 3, d2: 7, x: 0.1, want: 0.95747067981809675},
		{d1: 1, d2: 1, x: 1e8, want: 6.3661977024551545e-5},
		{d1: 3, d2: 7, x: 0, want: 1},
	} {
		f := F{D1: test.d1, D2: test.d2}
		got := f.Survival(test.x)
		if !scalar.EqualWithinRel(got, test.want, 1e-12) {
			t.Errorf("unexpected Survival(%v) for D1=%v, D2=%v: got %v, want %v", test.x, test.d1, test.d2, got, test.want)
		}
		if cdf := f.CDF(test.x); !scalar.EqualWithinAbs(cdf+got, 1, 1e-12) {
			t.Errorf("CDF(%v)+Survival(%v) = %v for D1=%v, D2=%v", test.x, test.x, cdf+got, test.d1, test.d2)
		}
	}
}
