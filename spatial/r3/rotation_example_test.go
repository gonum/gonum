// Copyright ©2027 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package r3_test

import (
	"fmt"
	"math"

	"gonum.org/v1/gonum/num/quat"
	"gonum.org/v1/gonum/spatial/r3"
)

func ExampleRotation_compose() {
	first := r3.NewRotation(math.Pi/2, r3.Vec{X: 1})
	second := r3.NewRotation(math.Pi/2, r3.Vec{Z: 1})

	// In a quaternion product, the right-hand rotation is applied first.
	combined := r3.Rotation(quat.Mul(quat.Number(second), quat.Number(first)))

	v := r3.Vec{X: 1, Y: 2, Z: 3}
	fmt.Printf("sequential: %.0f\n", second.Rotate(first.Rotate(v)))
	fmt.Printf("composed:   %.0f\n", combined.Rotate(v))

	// Output:
	// sequential: {3 1 2}
	// composed:   {3 1 2}
}
