// Copyright ©2015 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package topo

import (
	"reflect"
	"testing"

	"gonum.org/v1/gonum/graph"
	"gonum.org/v1/gonum/graph/simple"
	"gonum.org/v1/gonum/internal/order"
)

var cyclesInTests = []struct {
	g    []intset
	want [][]int64
}{
	{
		g: []intset{
			0: linksTo(1),
			1: linksTo(2, 7),
			2: linksTo(3, 6),
			3: linksTo(4),
			4: linksTo(2, 5),
			6: linksTo(3, 5),
			7: linksTo(0, 6),
		},
		want: [][]int64{
			{0, 1, 7, 0},
			{2, 3, 4, 2},
			{2, 6, 3, 4, 2},
		},
	},
	{
		g: []intset{
			0: linksTo(1, 2, 3),
			1: linksTo(2),
			2: linksTo(3),
			3: linksTo(1),
		},
		want: [][]int64{
			{1, 2, 3, 1},
		},
	},
	{
		g: []intset{
			0: linksTo(1),
			1: linksTo(0, 2),
			2: linksTo(1),
		},
		want: [][]int64{
			{0, 1, 0},
			{1, 2, 1},
		},
	},
	{
		g: []intset{
			0: linksTo(1),
			1: linksTo(2, 3),
			2: linksTo(4, 5),
			3: linksTo(4, 5),
			4: linksTo(6),
			5: nil,
			6: nil,
		},
		want: nil,
	},
	{
		g: []intset{
			0: linksTo(1),
			1: linksTo(2, 3, 4),
			2: linksTo(0, 3),
			3: linksTo(4),
			4: linksTo(3),
		},
		want: [][]int64{
			{0, 1, 2, 0},
			{3, 4, 3},
		},
	},
}

func TestDirectedCyclesIn(t *testing.T) {
	for i, test := range cyclesInTests {
		got := cycleIDs(DirectedCyclesIn(directedGraphFrom(test.g)))
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("unexpected johnson result for %d:\n\tgot:%#v\n\twant:%#v", i, got, test.want)
		}
	}
}

func TestDirectedCyclesSeq(t *testing.T) {
	for i, test := range cyclesInTests {
		seq := DirectedCyclesSeq(directedGraphFrom(test.g))

		// The iterator can be used more than once.
		for pass := 0; pass < 2; pass++ {
			var cycles [][]graph.Node
			for c := range seq {
				cycles = append(cycles, c)
			}
			got := cycleIDs(cycles)
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("unexpected johnson result for %d pass %d:\n\tgot:%#v\n\twant:%#v", i, pass, got, test.want)
			}
		}

		// Stopping early must not yield again.
		n := 0
		for range seq {
			n++
			break
		}
		if want := min(len(test.want), 1); n != want {
			t.Errorf("unexpected number of cycles before break for %d: got:%d want:%d", i, n, want)
		}
	}
}

func TestDirectedCyclesSeqStopsEarly(t *testing.T) {
	// A complete digraph on 20 nodes has more than 10^17 elementary
	// cycles, so this only finishes if the iterator is lazy.
	const n = 20
	g := simple.NewDirectedGraph()
	for u := 0; u < n; u++ {
		for v := 0; v < n; v++ {
			if u != v {
				g.SetEdge(simple.Edge{F: simple.Node(u), T: simple.Node(v)})
			}
		}
	}
	const want = 1000
	got := 0
	for c := range DirectedCyclesSeq(g) {
		if len(c) < 3 || c[0].ID() != c[len(c)-1].ID() {
			t.Fatalf("invalid cycle: %v", c)
		}
		got++
		if got == want {
			break
		}
	}
	if got != want {
		t.Errorf("unexpected number of cycles: got:%d want:%d", got, want)
	}
}

func directedGraphFrom(adj []intset) graph.Directed {
	g := simple.NewDirectedGraph()
	g.AddNode(simple.Node(-10)) // Make sure we test graphs with sparse IDs.
	for u, e := range adj {
		// Add nodes that are not defined by an edge.
		if g.Node(int64(u)) == nil {
			g.AddNode(simple.Node(u))
		}
		for v := range e {
			g.SetEdge(simple.Edge{F: simple.Node(u), T: simple.Node(v)})
		}
	}
	return g
}

// cycleIDs returns the node IDs of cycles in sorted order.
func cycleIDs(cycles [][]graph.Node) [][]int64 {
	var ids [][]int64
	if cycles != nil {
		ids = make([][]int64, len(cycles))
	}
	for i, c := range cycles {
		ids[i] = make([]int64, len(c))
		for j, n := range c {
			ids[i][j] = n.ID()
		}
	}
	// johnson.circuit does range iteration over maps,
	// so sort to ensure consistent ordering.
	order.BySliceValues(ids)
	return ids
}
