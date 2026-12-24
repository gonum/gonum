// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package card_test

import (
	"fmt"
	"hash/fnv"
	"log"

	"gonum.org/v1/gonum/stat/card"
)

func ExampleHyperLogLog64_CoCountML() {
	a, err := card.NewHyperLogLog64(14, fnv.New64a())
	if err != nil {
		log.Fatal(err)
	}
	b, err := card.NewHyperLogLog64(14, fnv.New64a())
	if err != nil {
		log.Fatal(err)
	}

	// Write 60000 items to a and 50000 to b, with 20000 in common.
	// FNV does not mix the final bytes of its input well, so
	// the part of the item that varies is placed first.
	for i := range 90000 {
		item := fmt.Appendf(nil, "%d item", i)
		if i < 60000 {
			a.Write(item)
		}
		if i >= 40000 {
			b.Write(item)
		}
	}

	aOnly, bOnly, both, err := a.CoCountML(b)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("a only: %.2g\n", aOnly)
	fmt.Printf("b only: %.2g\n", bOnly)
	fmt.Printf("both: %.2g\n", both)

	// Output:
	// a only: 4e+04
	// b only: 3e+04
	// both: 2e+04
}

func ExampleHyperLogLog64_Compress() {
	a, err := card.NewHyperLogLog64(16, fnv.New64a())
	if err != nil {
		log.Fatal(err)
	}
	b, err := card.NewHyperLogLog64(14, fnv.New64a())
	if err != nil {
		log.Fatal(err)
	}
	for i := range 90000 {
		item := fmt.Appendf(nil, "%d item", i)
		if i < 60000 {
			a.Write(item)
		}
		if i >= 40000 {
			b.Write(item)
		}
	}

	// The sketches have different precisions, so reduce the
	// precision of a to match b before finding their union.
	err = a.Compress(a, 14)
	if err != nil {
		log.Fatal(err)
	}
	var u card.HyperLogLog64
	err = u.Union(a, b)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("union: %.1g\n", u.CountML())

	// Output:
	// union: 9e+04
}
