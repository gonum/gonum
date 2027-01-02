// Copyright ©2019 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gonum

import (
	"testing"

	"gonum.org/v1/gonum/blas"
	"gonum.org/v1/gonum/blas/testblas"
)

func TestZgemm(t *testing.T)  { testblas.ZgemmTest(t, impl) }
func TestZhemm(t *testing.T)  { testblas.ZhemmTest(t, impl) }
func TestZherk(t *testing.T)  { testblas.ZherkTest(t, impl) }
func TestZher2k(t *testing.T) { testblas.Zher2kTest(t, impl) }
func TestZsymm(t *testing.T)  { testblas.ZsymmTest(t, impl) }
func TestZsyrk(t *testing.T)  { testblas.ZsyrkTest(t, impl) }
func TestZsyr2k(t *testing.T) { testblas.Zsyr2kTest(t, impl) }
func TestZtrmm(t *testing.T)  { testblas.ZtrmmTest(t, impl) }
func TestZtrsm(t *testing.T)  { testblas.ZtrsmTest(t, impl) }

func TestZtrsmLeftDiagonal(t *testing.T) {
	// 49 * (1/49) rounds below 1; the reciprocal of 2^-1024 overflows.
	for _, d := range []complex128{49, 0x1p-1024} {
		for _, uplo := range []blas.Uplo{blas.Upper, blas.Lower} {
			for _, trans := range []blas.Transpose{blas.NoTrans, blas.Trans, blas.ConjTrans} {
				b := []complex128{d, 0}
				impl.Ztrsm(blas.Left, uplo, trans, blas.NonUnit, 1, 2, 1, []complex128{d}, 1, b, 2)
				if b[0] != 1 || b[1] != 0 {
					t.Errorf("d=%v uplo=%c trans=%c: got %v, want [1 0]", d, uplo, trans, b)
				}
			}
		}
	}
}
