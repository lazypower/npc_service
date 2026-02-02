package phase4

// UnionFind implements a disjoint-set data structure for clustering
type UnionFind struct {
	parent []int
	rank   []int
	size   []int
}

// NewUnionFind creates a new union-find structure with n elements
func NewUnionFind(n int) *UnionFind {
	parent := make([]int, n)
	rank := make([]int, n)
	size := make([]int, n)

	for i := 0; i < n; i++ {
		parent[i] = i
		size[i] = 1
	}

	return &UnionFind{
		parent: parent,
		rank:   rank,
		size:   size,
	}
}

// Find returns the root of the set containing x (with path compression)
func (uf *UnionFind) Find(x int) int {
	if uf.parent[x] != x {
		uf.parent[x] = uf.Find(uf.parent[x])
	}
	return uf.parent[x]
}

// Union merges the sets containing x and y (with union by rank)
func (uf *UnionFind) Union(x, y int) {
	rootX := uf.Find(x)
	rootY := uf.Find(y)

	if rootX == rootY {
		return
	}

	// Union by rank
	if uf.rank[rootX] < uf.rank[rootY] {
		uf.parent[rootX] = rootY
		uf.size[rootY] += uf.size[rootX]
	} else if uf.rank[rootX] > uf.rank[rootY] {
		uf.parent[rootY] = rootX
		uf.size[rootX] += uf.size[rootY]
	} else {
		uf.parent[rootY] = rootX
		uf.size[rootX] += uf.size[rootY]
		uf.rank[rootX]++
	}
}

// Connected returns true if x and y are in the same set
func (uf *UnionFind) Connected(x, y int) bool {
	return uf.Find(x) == uf.Find(y)
}

// Size returns the size of the set containing x
func (uf *UnionFind) Size(x int) int {
	return uf.size[uf.Find(x)]
}

// GetClusters returns all clusters as lists of indices
func (uf *UnionFind) GetClusters() [][]int {
	// Group elements by their root
	groups := make(map[int][]int)
	for i := range uf.parent {
		root := uf.Find(i)
		groups[root] = append(groups[root], i)
	}

	// Convert map to slice
	clusters := make([][]int, 0, len(groups))
	for _, members := range groups {
		clusters = append(clusters, members)
	}

	return clusters
}

// NumClusters returns the number of distinct clusters
func (uf *UnionFind) NumClusters() int {
	seen := make(map[int]struct{})
	for i := range uf.parent {
		seen[uf.Find(i)] = struct{}{}
	}
	return len(seen)
}

// ClusterEntitiesBySimilarity clusters entities using a similarity function and threshold
func ClusterEntitiesBySimilarity(n int, similarityFunc func(i, j int) float64, threshold float64) *UnionFind {
	uf := NewUnionFind(n)

	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			sim := similarityFunc(i, j)
			if sim >= threshold {
				uf.Union(i, j)
			}
		}
	}

	return uf
}
