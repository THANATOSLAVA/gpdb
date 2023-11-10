package cluster

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"sort"
)

var _ = Describe("karmarkar karp test", func() {
	It("test karmarkar karp", func() {
		cases := []struct {
			loads    []int
			k        int
			expected [][]int
		}{
			{
				loads:    []int{8, 7, 6, 5, 4},
				k:        2,
				expected: [][]int{{4, 7, 5}, {8, 6}},
			},
			{
				loads:    []int{8, 7, 6, 5, 4},
				k:        3,
				expected: [][]int{{4, 7}, {5, 6}, {8}},
			},
			{
				loads:    []int{5, 5, 5, 4, 4, 3, 3, 1},
				k:        3,
				expected: [][]int{{5, 3, 3}, {5, 1, 4}, {4, 5}},
			},
			{
				loads:    []int{5, 5, 5, 4, 4, 3, 3, 1},
				k:        9,
				expected: [][]int{{5}, {5}, {5}, {4}, {4}, {3}, {3}, {1}, {}},
			},
			{
				loads:    []int{5, 5, 5, 4, 4, 3, 3, 1},
				k:        0,
				expected: [][]int{},
			},
			{
				loads:    []int{},
				k:        2,
				expected: nil,
			},
			{
				loads:    []int{},
				k:        0,
				expected: nil,
			},
		}
		for _, c := range cases {
			var jobs []*JobEntity
			for _, load := range c.loads {
				job := JobEntity{
					Schedule: struct {
						Load     int    `json:"load,omitempty"`
						Instance string `json:"instance,omitempty"`
					}{
						Load: load,
					}}
				jobs = append(jobs, &job)
			}
			p := KarmarkarKarp(jobs, c.k)
			Expect(subsetEquals(p.subsets, c.expected)).To(BeTrue())
		}
	})
})

func subsetEquals(sets []Subset, expected [][]int) bool {
	if len(sets) != len(expected) {
		return false
	}
	for i, set := range sets {
		if len(set.Jobs) != len(expected[i]) {
			return false
		}
		sort.SliceStable(set.Jobs, func(i, j int) bool {
			return set.Jobs[i].Schedule.Load < set.Jobs[j].Schedule.Load
		})
		sort.SliceStable(expected[i], func(p, q int) bool {
			return expected[i][p] < expected[i][q]
		})
		for j, member := range set.Jobs {
			if member.Schedule.Load != expected[i][j] {
				return false
			}
		}
	}
	return true
}
