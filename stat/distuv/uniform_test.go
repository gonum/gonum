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

func TestUniformProb(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		min, max, x, want float64
	}{
		{0, 1, 1, 1},
		{2, 4, 0, 0},
		{2, 4, 5, 0},
		{2, 4, 3, 0.5},
		{0, 100, 1, 0.01},
		{-1, 1, -1.5, 0},
		{-1, 1, 1.5, 0},
	} {
		u := Uniform{test.min, test.max, nil}
		pdf := u.Prob(test.x)
		if !scalar.EqualWithinAbsOrRel(pdf, test.want, 1e-15, 1e-15) {
			t.Errorf("PDF mismatch, x = %v, min = %v, max = %v. Got %v, want %v", test.x, test.min, test.max, pdf, test.want)
		}
		logWant := math.Log(test.want)
		logPdf := u.LogProb(test.x)
		if !scalar.EqualWithinAbsOrRel(logPdf, logWant, 1e-15, 1e-15) {
			t.Errorf("Log PDF mismatch, x = %v, min = %v, max = %v. Got %v, want %v", test.x, test.min, test.max, logPdf, logWant)
		}
	}
}

func TestUniformCDFSurvival(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		min, max, x, want float64
	}{
		{0, 1, 1, 1},
		{0, 100, 100, 1},
		{0, 100, 0, 0},
		{0, 100, 50, 0.5},
		{0, 50, 10, 0.2},
		{-1, 1, -1.5, 0},
		{-1, 1, 1.5, 1},
	} {
		u := Uniform{test.min, test.max, nil}
		cdf := u.CDF(test.x)
		if !scalar.EqualWithinAbsOrRel(cdf, test.want, 1e-15, 1e-15) {
			t.Errorf("CDF mismatch, x = %v, min = %v, max = %v. Got %v, want %v", test.x, test.min, test.max, cdf, test.want)
		}
		survival := u.Survival(test.x)
		if !scalar.EqualWithinAbsOrRel(survival, 1-test.want, 1e-15, 1e-15) {
			t.Errorf("CDF mismatch, x = %v, min = %v, max = %v. Got %v, want %v", test.x, test.min, test.max, survival, 1-test.want)
		}
	}
}

func TestUniform(t *testing.T) {
	t.Parallel()
	src := rand.New(rand.NewPCG(1, 1))
	for i, b := range []Uniform{
		{1, 2, src},
		{0, 100, src},
		{50, 60, src},
	} {
		testUniform(t, b, i)
	}
}

func testUniform(t *testing.T, u Uniform, i int) {
	const (
		tol  = 1e-2
		n    = 1e5
		bins = 50
	)
	x := make([]float64, n)
	generateSamples(x, u)
	sort.Float64s(x)

	testRandLogProbContinuous(t, i, 0, x, u, tol, bins)
	checkMean(t, i, x, u, tol)
	checkVarAndStd(t, i, x, u, tol)
	checkExKurtosis(t, i, x, u, 7e-2)
	checkProbContinuous(t, i, x, u.Min, u.Max, u, 1e-10)
	checkQuantileCDFSurvival(t, i, x, u, 1e-2)
	checkEntropy(t, i, x, u, tol)
	checkSkewness(t, i, x, u, tol)
	checkMedian(t, i, x, u, tol)
	testDerivParam(t, &u)
}

func TestUniformScore(t *testing.T) {
	t.Parallel()
	u := Uniform{0, 1, nil}
	for _, test := range []struct {
		x, wantMin, wantMax float64
	}{
		{-0.001, math.NaN(), math.NaN()},
		{0, math.NaN(), -1},
		{1, 1, math.NaN()},
		{1.001, math.NaN(), math.NaN()},
	} {
		score := u.Score(nil, test.x)
		if !scalar.Same(score[0], test.wantMin) {
			t.Errorf("Score[0] mismatch for at %g: got %v, want %g", test.x, score[0], test.wantMin)
		}
		if !scalar.Same(score[1], test.wantMax) {
			t.Errorf("Score[1] mismatch for at %g: got %v, want %g", test.x, score[1], test.wantMax)
		}
	}
}

func TestUniformScoreInput(t *testing.T) {
	t.Parallel()
	u := Uniform{0, 1, nil}
	scoreInput := u.ScoreInput(0.5)
	if scoreInput != 0 {
		t.Errorf("Mismatch in input score for U(0, 1) at x == 0.5: got %v, want 0", scoreInput)
	}
	xs := []float64{-0.0001, 0, 1, 1.0001}
	for _, x := range xs {
		scoreInput = u.ScoreInput(x)
		if !math.IsNaN(scoreInput) {
			t.Errorf("Expected NaN score input for U(0, 1) at x == %g, got %v", x, scoreInput)
		}
	}
}

func TestUniformWideSupport(t *testing.T) {
	t.Parallel()
	u := Uniform{Min: -1e308, Max: 1e308, Src: rand.NewPCG(1, 2)}
	// The support is symmetric; quarters of its width land at these values
	// even though the full width 2e308 is larger than MaxFloat64.
	for _, test := range []struct{ x, p float64 }{
		{-1e308, 0}, {-5e307, 0.25}, {0, 0.5}, {5e307, 0.75}, {1e308, 1},
	} {
		if got := u.CDF(test.x); got != test.p {
			t.Errorf("CDF(%g) = %g; want %g", test.x, got, test.p)
		}
		if got := u.Survival(test.x); got != 1-test.p {
			t.Errorf("Survival(%g) = %g; want %g", test.x, got, 1-test.p)
		}
		if got := u.Quantile(test.p); got != test.x {
			t.Errorf("Quantile(%g) = %g; want %g", test.p, got, test.x)
		}
	}
	for range 100 {
		x := u.Rand()
		if math.IsNaN(x) || x < u.Min || x > u.Max {
			t.Fatalf("Rand() = %g, outside [%g, %g]", x, u.Min, u.Max)
		}
	}

	for _, test := range []struct{ min, max, midpoint float64 }{
		{1e308, 1.7e308, 1.35e308},
		{-1.7e308, -1e308, -1.35e308},
	} {
		u := Uniform{Min: test.min, Max: test.max}
		if got := u.Mean(); !scalar.EqualWithinRel(got, test.midpoint, 1e-15) {
			t.Errorf("%+v Mean() = %g; want %g", u, got, test.midpoint)
		}
		if got := u.Median(); !scalar.EqualWithinRel(got, test.midpoint, 1e-15) {
			t.Errorf("%+v Median() = %g; want %g", u, got, test.midpoint)
		}
	}
}
