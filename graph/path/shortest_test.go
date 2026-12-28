// Copyright ©2023 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package path

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"gonum.org/v1/gonum/graph"
	"gonum.org/v1/gonum/graph/graphs/gen"
	"gonum.org/v1/gonum/graph/simple"
	"gonum.org/v1/gonum/internal/order"
)

var shortestTests = []struct {
	n, d int
	p    float64
	seed uint64
}{
	{n: 100, d: 2, p: 0.5, seed: 1},
	{n: 200, d: 2, p: 0.5, seed: 1},
	{n: 100, d: 4, p: 0.25, seed: 1},
	{n: 200, d: 4, p: 0.25, seed: 1},
	{n: 100, d: 16, p: 0.1, seed: 1},
	{n: 200, d: 16, p: 0.1, seed: 1},
}

func TestShortestAlts(t *testing.T) {
	for _, test := range shortestTests {
		t.Run(fmt.Sprintf("AllTo_%d×%d|%v", test.n, test.d, test.p), func(t *testing.T) {
			g := simple.NewDirectedGraph()
			gen.SmallWorldsBB(g, test.n, test.d, test.p, rand.New(rand.NewPCG(test.seed, test.seed)))
			all := allShortest(DijkstraAllPaths(g))

			for uid := int64(0); uid < int64(test.n); uid++ {
				p := DijkstraAllFrom(g.Node(uid), g)
				for vid := int64(0); vid < int64(test.n); vid++ {
					got, gotW := p.AllTo(vid)
					want, wantW := all.AllBetween(uid, vid)
					if gotW != wantW {
						t.Errorf("mismatched weight: got:%f want:%f", gotW, wantW)
						continue
					}

					var gotPaths [][]int64
					if len(got) != 0 {
						gotPaths = make([][]int64, len(got))
					}
					for i, p := range got {
						for _, v := range p {
							gotPaths[i] = append(gotPaths[i], v.ID())
						}
					}
					order.BySliceValues(gotPaths)
					var wantPaths [][]int64
					if len(want) != 0 {
						wantPaths = make([][]int64, len(want))
					}
					for i, p := range want {
						for _, v := range p {
							wantPaths[i] = append(wantPaths[i], v.ID())
						}
					}
					order.BySliceValues(wantPaths)
					if !reflect.DeepEqual(gotPaths, wantPaths) {
						t.Errorf("unexpected shortest paths %d --> %d:\ngot: %v\nwant:%v",
							uid, vid, gotPaths, wantPaths)
					}
				}
			}
		})
	}
}

func TestAllShortest(t *testing.T) {
	for _, test := range shortestTests {
		t.Run(fmt.Sprintf("AllBetween_%d×%d|%v", test.n, test.d, test.p), func(t *testing.T) {
			g := simple.NewDirectedGraph()
			gen.SmallWorldsBB(g, test.n, test.d, test.p, rand.New(rand.NewPCG(test.seed, test.seed)))

			p := DijkstraAllPaths(g)
			for uid := int64(0); uid < int64(test.n); uid++ {
				for vid := int64(0); vid < int64(test.n); vid++ {
					got, gotW := p.AllBetween(uid, vid)
					want, wantW := allShortest(p).AllBetween(uid, vid) // Compare to naive.
					if gotW != wantW {
						t.Errorf("mismatched weight: got:%f want:%f", gotW, wantW)
						continue
					}

					var gotPaths [][]int64
					if len(got) != 0 {
						gotPaths = make([][]int64, len(got))
					}
					for i, p := range got {
						for _, v := range p {
							gotPaths[i] = append(gotPaths[i], v.ID())
						}
					}
					order.BySliceValues(gotPaths)
					var wantPaths [][]int64
					if len(want) != 0 {
						wantPaths = make([][]int64, len(want))
					}
					for i, p := range want {
						for _, v := range p {
							wantPaths[i] = append(wantPaths[i], v.ID())
						}
					}
					order.BySliceValues(wantPaths)
					if !reflect.DeepEqual(gotPaths, wantPaths) {
						t.Errorf("unexpected shortest paths %d --> %d:\ngot: %v\nwant:%v",
							uid, vid, gotPaths, wantPaths)
					}
				}
			}
		})
	}
}

func TestShortestZeroWeightCycles(t *testing.T) {
	// Path selection is random. On the graph in issue #2185 about one
	// walk in 25 for an affected pair used to return a nonexistent edge.
	const trials = 1000
	t.Run("issue2185", func(t *testing.T) {
		g := simple.NewWeightedUndirectedGraph(0, math.Inf(1))
		for _, e := range [][2]simple.Node{{0, 2}, {0, 4}, {2, 3}, {2, 4}, {4, 5}} {
			g.SetWeightedEdge(g.NewWeightedEdge(e[0], e[1], 0))
		}
		g.SetWeightedEdge(g.NewWeightedEdge(simple.Node(0), simple.Node(5), 1))
		testShortestPaths(t, g, trials)
	})

	t.Run("directed", func(t *testing.T) {
		// After erasing 1→2→3→1, taking 1→4→5→3 would truncate
		// the path at the old position of 3, inventing the edge 4→3.
		// Taking the longer branch first would instead re-extend the
		// path on revisiting 3, resurrecting 5 and inventing 2→5.
		g := simple.NewWeightedDirectedGraph(0, math.Inf(1))
		for _, e := range [][2]simple.Node{{1, 2}, {2, 3}, {1, 4}, {4, 5}, {5, 3}, {3, 1}} {
			g.SetWeightedEdge(g.NewWeightedEdge(e[0], e[1], 0))
		}
		g.SetWeightedEdge(g.NewWeightedEdge(simple.Node(0), simple.Node(1), 1))
		g.SetWeightedEdge(g.NewWeightedEdge(simple.Node(3), simple.Node(6), 1))
		testShortestPaths(t, g, trials)
	})
}

func TestShortestRandom(t *testing.T) {
	rnd := rand.New(rand.NewPCG(2185, 2185))
	for i := range 20 {
		// Keep graphs small so we can enumerate all shortest paths.
		g := simple.NewWeightedDirectedGraph(0, math.Inf(1))
		n := 4 + rnd.IntN(4)
		for u := range n {
			g.AddNode(simple.Node(u))
		}
		for u := range n {
			for v := range n {
				if u != v && rnd.IntN(2) == 0 {
					g.SetWeightedEdge(g.NewWeightedEdge(simple.Node(u), simple.Node(v), float64(rnd.IntN(2))))
				}
			}
		}
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			testShortestPaths(t, g, 10)
		})
	}
}

func testShortestPaths(t *testing.T, g graph.Weighted, trials int) {
	nodes := graph.NodesOf(g.Nodes())
	checkFrom := func(t *testing.T, p ShortestAlts) {
		for _, v := range nodes {
			paths, want := p.AllTo(v.ID())
			for range trials {
				path, w, _ := p.To(v.ID())
				checkShortestPath(t, g, p.From().ID(), v.ID(), path, w, paths, want)
			}
		}
	}
	t.Run("DijkstraAllFrom", func(t *testing.T) {
		for _, u := range nodes {
			checkFrom(t, DijkstraAllFrom(u, g))
		}
	})
	t.Run("BellmanFordAllFrom", func(t *testing.T) {
		for _, u := range nodes {
			p, ok := BellmanFordAllFrom(u, g)
			if !ok {
				t.Fatal("unexpected negative cycle")
			}
			checkFrom(t, p)
		}
	})

	f, ok := FloydWarshall(g)
	if !ok {
		t.Fatal("unexpected negative cycle in FloydWarshall")
	}
	j, ok := JohnsonAllPaths(g)
	if !ok {
		t.Fatal("unexpected negative cycle in JohnsonAllPaths")
	}
	for _, test := range []struct {
		name string
		p    AllShortest
	}{
		{"DijkstraAllPaths", DijkstraAllPaths(g)},
		{"FloydWarshall", f},
		{"JohnsonAllPaths", j},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, u := range nodes {
				for _, v := range nodes {
					paths, want := test.p.AllBetween(u.ID(), v.ID())
					for range trials {
						path, w, _ := test.p.Between(u.ID(), v.ID())
						checkShortestPath(t, g, u.ID(), v.ID(), path, w, paths, want)
					}
				}
			}
		})
	}
}

func checkShortestPath(t *testing.T, g graph.Weighted, from, to int64, path []graph.Node, w float64, paths [][]graph.Node, want float64) {
	if w != want {
		t.Fatalf("unexpected weight for %d→%d: got %v want %v", from, to, w, want)
	}
	if math.IsInf(w, 1) && path == nil && len(paths) == 0 {
		return
	}
	if len(path) == 0 || path[0].ID() != from || path[len(path)-1].ID() != to {
		t.Fatalf("wrong endpoints for %d→%d: %v", from, to, path)
	}
	var sum float64
	seen := make(map[int64]bool)
	for i, v := range path {
		if seen[v.ID()] {
			t.Fatalf("repeated node %d in path %v", v.ID(), path)
		}
		seen[v.ID()] = true
		if i != 0 {
			weight, ok := g.Weight(path[i-1].ID(), v.ID())
			if !ok {
				t.Fatalf("missing edge %d→%d in path %v", path[i-1].ID(), v.ID(), path)
			}
			sum += weight
		}
	}
	if sum != w {
		t.Fatalf("weight of path %v is %v, reported %v", path, sum, w)
	}
	if !slices.ContainsFunc(paths, func(p []graph.Node) bool { return isSamePath(p, path) }) {
		t.Fatalf("path %v not among shortest paths %v", path, paths)
	}
}

// allShortest implements an allocation-naive AllBetween.
type allShortest AllShortest

// at returns a slice of node indexes into p.nodes for nodes that are mid points
// between nodes indexed by from and to.
func (p allShortest) at(from, to int) (mid []int) {
	return p.next[from+to*len(p.nodes)]
}

// AllBetween returns all shortest paths from u to v and the weight of the paths. Paths
// containing zero-weight cycles are not returned. If a negative cycle exists between
// u and v, paths is returned nil and weight is returned as -Inf.
func (p allShortest) AllBetween(uid, vid int64) (paths [][]graph.Node, weight float64) {
	from, fromOK := p.indexOf[uid]
	to, toOK := p.indexOf[vid]
	if !fromOK || !toOK || len(p.at(from, to)) == 0 {
		if uid == vid {
			if !fromOK {
				return [][]graph.Node{{node(uid)}}, 0
			}
			return [][]graph.Node{{p.nodes[from]}}, 0
		}
		return nil, math.Inf(1)
	}

	weight = p.dist.At(from, to)
	if math.Float64bits(weight) == defacedBits {
		return nil, math.Inf(-1)
	}

	var n graph.Node
	if p.forward {
		n = p.nodes[from]
	} else {
		n = p.nodes[to]
	}
	seen := make([]bool, len(p.nodes))
	paths = p.allBetween(from, to, seen, []graph.Node{n}, nil)

	return paths, weight
}

// allBetween recursively constructs a slice of paths extending from the node
// indexed into p.nodes by from to the node indexed by to. len(seen) must match
// the number of nodes held by the receiver. The path parameter is the current
// working path and the results are written into paths.
func (p allShortest) allBetween(from, to int, seen []bool, path []graph.Node, paths [][]graph.Node) [][]graph.Node {
	if p.forward {
		seen[from] = true
	} else {
		seen[to] = true
	}
	if from == to {
		if path == nil {
			return paths
		}
		if !p.forward {
			slices.Reverse(path)
		}
		return append(paths, path)
	}
	first := true
	for _, n := range p.at(from, to) {
		if seen[n] {
			continue
		}
		if first {
			path = append([]graph.Node(nil), path...)
			first = false
		}
		if p.forward {
			from = n
		} else {
			to = n
		}
		path = path[:len(path):len(path)]
		paths = p.allBetween(from, to, append([]bool(nil), seen...), append(path, p.nodes[n]), paths)
	}
	return paths
}

var shortestBenchmarks = []struct {
	n, d int
	p    float64
	seed uint64
}{
	{n: 100, d: 2, p: 0.5, seed: 1},
	{n: 1000, d: 2, p: 0.5, seed: 1},
	{n: 100, d: 4, p: 0.25, seed: 1},
	{n: 1000, d: 4, p: 0.25, seed: 1},
	{n: 100, d: 16, p: 0.1, seed: 1},
	{n: 1000, d: 16, p: 0.1, seed: 1},
}

func BenchmarkShortestAlts(b *testing.B) {
	for _, bench := range shortestBenchmarks {
		g := simple.NewDirectedGraph()
		gen.SmallWorldsBB(g, bench.n, bench.d, bench.p, rand.New(rand.NewPCG(bench.seed, bench.seed)))

		// Find the widest path set.
		var (
			bestP   ShortestAlts
			bestVid int64
			n       int
		)
		for uid := int64(0); uid < int64(bench.n); uid++ {
			p := DijkstraAllFrom(g.Node(uid), g)
			for vid := int64(0); vid < int64(bench.n); vid++ {
				paths, _ := p.AllTo(vid)
				if len(paths) > n {
					n = len(paths)
					bestP = p
					bestVid = vid
				}
			}
		}

		b.Run(fmt.Sprintf("AllTo_%d×%d|%v(%d)", bench.n, bench.d, bench.p, n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				paths, _ := bestP.AllTo(bestVid)
				if len(paths) != n {
					b.Errorf("unexpected number of paths: got:%d want:%d", len(paths), n)
				}
			}
		})
		b.Run(fmt.Sprintf("AllToFunc_%d×%d|%v(%d)", bench.n, bench.d, bench.p, n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				var paths int
				bestP.AllToFunc(bestVid, func(_ []graph.Node) { paths++ })
				if paths != n {
					b.Errorf("unexpected number of paths: got:%d want:%d", paths, n)
				}
			}
		})
	}
}

func BenchmarkAllShortest(b *testing.B) {
	shortestPathAlgs := []struct {
		name string
		fn   func(g graph.Graph) AllShortest
	}{
		{
			name: "DijkstraAllPaths",
			fn:   DijkstraAllPaths,
		},
		{
			name: "FloydWarshall",
			fn: func(g graph.Graph) AllShortest {
				p, _ := FloydWarshall(g)
				return p
			},
		},
	}

	for _, bench := range shortestBenchmarks {
		for _, f := range shortestPathAlgs {
			g := simple.NewDirectedGraph()
			gen.SmallWorldsBB(g, bench.n, bench.d, bench.p, rand.New(rand.NewPCG(bench.seed, bench.seed)))
			p := f.fn(g)

			// Find the widest path set.
			var (
				bestUid, bestVid int64
				n                int
			)
			for uid := int64(0); uid < int64(bench.n); uid++ {
				for vid := int64(0); vid < int64(bench.n); vid++ {
					paths, _ := p.AllBetween(uid, vid)
					if len(paths) > n {
						n = len(paths)
						bestUid = uid
						bestVid = vid
					}
				}
			}

			b.Run(fmt.Sprintf("%s_Between_%d×%d|%v(%d)", f.name, bench.n, bench.d, bench.p, n), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					path, _, _ := p.Between(bestUid, bestVid)
					if len(path) == 0 {
						b.Errorf("unexpected empty path: got:%d want:%d", len(path), 0)
					}
				}
			})
			b.Run(fmt.Sprintf("%s_AllBetween_%d×%d|%v(%d)", f.name, bench.n, bench.d, bench.p, n), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					paths, _ := p.AllBetween(bestUid, bestVid)
					if len(paths) != n {
						b.Errorf("unexpected number of paths: got:%d want:%d", len(paths), n)
					}
				}
			})
			b.Run(fmt.Sprintf("%s_AllBetweenFunc_%d×%d|%v(%d)", f.name, bench.n, bench.d, bench.p, n), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					var paths int
					p.AllBetweenFunc(bestUid, bestVid, func(_ []graph.Node) { paths++ })
					if paths != n {
						b.Errorf("unexpected number of paths: got:%d want:%d", paths, n)
					}
				}
			})
		}
	}
}
