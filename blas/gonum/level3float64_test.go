// Copyright ©2014 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gonum

import (
	"testing"

	"gonum.org/v1/gonum/blas"
	"gonum.org/v1/gonum/blas/testblas"
)

func TestDgemm(t *testing.T) {
	testblas.TestDgemm(t, impl)
}

func TestDsymm(t *testing.T) {
	testblas.DsymmTest(t, impl)
}

func TestDtrsm(t *testing.T) {
	testblas.DtrsmTest(t, impl)
}

func TestDsyrk(t *testing.T) {
	testblas.DsyrkTest(t, impl)
}

func TestDsyr2k(t *testing.T) {
	testblas.Dsyr2kTest(t, impl)
}

func TestDtrmm(t *testing.T) {
	testblas.DtrmmTest(t, impl)
}

func TestDtrsmLeftDiagonal(t *testing.T) {
	// 49 * (1/49) rounds below 1; the reciprocal of 2^-1024 overflows.
	for _, d := range []float64{49, 0x1p-1024} {
		for _, uplo := range []blas.Uplo{blas.Upper, blas.Lower} {
			for _, trans := range []blas.Transpose{blas.NoTrans, blas.Trans, blas.ConjTrans} {
				b := []float64{d, 0}
				impl.Dtrsm(blas.Left, uplo, trans, blas.NonUnit, 1, 2, 1, []float64{d}, 1, b, 2)
				if b[0] != 1 || b[1] != 0 {
					t.Errorf("d=%v uplo=%c trans=%c: got %v, want [1 0]", d, uplo, trans, b)
				}
			}
		}
	}
}
