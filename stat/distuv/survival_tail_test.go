// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package distuv

import (
	"math"
	"testing"

	"gonum.org/v1/gonum/floats/scalar"
)

func TestSurvivalUpperTail(t *testing.T) {
	t.Parallel()
	// Reference values were evaluated with mpmath at 65 decimal digits.
	// For Triangle, x = 1-2^-40, so the survival probability is exactly 2^-79.
	for _, test := range []struct {
		name    string
		dist    interface{ Survival(float64) float64 }
		x, want float64
	}{
		{"normal", Normal{Mu: 0, Sigma: 1}, 10, 7.619853024160526065973343251599308e-24},
		{"normal shifted", Normal{Mu: 3, Sigma: 2}, 23, 7.619853024160526065973343251599308e-24},
		{"lognormal", LogNormal{Mu: 0, Sigma: 1}, math.Exp(10), 7.619853024160526065973343251599308e-24},
		{"binomial", Binomial{N: 10000, P: 0.5}, 5500, 6.332825726791050701812768299039866e-24},
		{"binomial fractional", Binomial{N: 10000, P: 0.5}, 5500.75, 6.332825726791050701812768299039866e-24},
		{"poisson", Poisson{Lambda: 1}, 20, 7.542625077205278476019579100833960e-21},
		{"poisson fractional", Poisson{Lambda: 1}, 20.75, 7.542625077205278476019579100833960e-21},
		{"gumbel", GumbelRight{Mu: 0, Beta: 1}, 40, 4.248354255291588986304977843631582e-18},
		{"gumbel shifted", GumbelRight{Mu: 2, Beta: 3}, 122, 4.248354255291588986304977843631582e-18},
		{"f", F{D1: 1, D2: 1}, 1e16, 6.366197723675813218548759745706806e-9},
		{"triangle", NewTriangle(0, 1, 0.5, nil), 1 - math.Ldexp(1, -40), math.Ldexp(1, -79)},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := test.dist.Survival(test.x)
			if !scalar.EqualWithinRel(got, test.want, 1e-10) {
				t.Errorf("unexpected survival: got %.17g, want %.17g", got, test.want)
			}
		})
	}
}

func TestSurvivalSupportEndpoints(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		dist    interface{ Survival(float64) float64 }
		x, want float64
	}{
		{"normal lower", Normal{Mu: 0, Sigma: 1}, math.Inf(-1), 1},
		{"normal upper", Normal{Mu: 0, Sigma: 1}, math.Inf(1), 0},
		{"lognormal lower", LogNormal{Mu: 0, Sigma: 1}, 0, 1},
		{"lognormal upper", LogNormal{Mu: 0, Sigma: 1}, math.Inf(1), 0},
		{"binomial below", Binomial{N: 10, P: 0.5}, -0.5, 1},
		{"binomial upper", Binomial{N: 10, P: 0.5}, 10, 0},
		{"binomial above", Binomial{N: 10, P: 0.5}, math.Inf(1), 0},
		{"binomial zero p", Binomial{N: 10, P: 0}, 0, 0},
		{"binomial one p", Binomial{N: 10, P: 1}, 9, 1},
		{"binomial one p upper", Binomial{N: 10, P: 1}, 10, 0},
		{"poisson below", Poisson{Lambda: 1}, -0.5, 1},
		{"poisson upper", Poisson{Lambda: 1}, math.Inf(1), 0},
		{"gumbel lower", GumbelRight{Mu: 0, Beta: 1}, math.Inf(-1), 1},
		{"gumbel upper", GumbelRight{Mu: 0, Beta: 1}, math.Inf(1), 0},
		{"f below", F{D1: 1, D2: 1}, -1, 1},
		{"f lower", F{D1: 1, D2: 1}, 0, 1},
		{"f upper", F{D1: 1, D2: 1}, math.Inf(1), 0},
		{"triangle lower", NewTriangle(0, 1, 0.5, nil), 0, 1},
		{"triangle mode", NewTriangle(0, 1, 0.5, nil), 0.5, 0.5},
		{"triangle upper", NewTriangle(0, 1, 0.5, nil), 1, 0},
		{"triangle left mode", NewTriangle(0, 1, 0, nil), 0, 1},
		{"triangle right mode", NewTriangle(0, 1, 1, nil), 1, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.dist.Survival(test.x); got != test.want {
				t.Errorf("unexpected survival: got %g, want %g", got, test.want)
			}
		})
	}
}
