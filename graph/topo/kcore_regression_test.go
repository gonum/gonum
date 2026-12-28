package topo

import (
	"testing"

	"gonum.org/v1/gonum/graph/simple"
)

func TestKCoreBeyondDegeneracy(t *testing.T) {
	g := simple.NewUndirectedGraph()
	g.SetEdge(simple.Edge{F: simple.Node(1), T: simple.Node(2)})

	for _, k := range []int{2, 3, 4, 10} {
		got := KCore(k, g)
		if len(got) != 0 {
			t.Errorf("KCore(%d, g) = %v; want empty core", k, got)
		}
	}
}
