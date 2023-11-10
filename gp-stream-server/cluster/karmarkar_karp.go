package cluster

import (
	"container/heap"
	"sort"
)

// KarmarkarKarp is an algorithm for solving the partition problem and the multiway number partitioning,
// we try to allocate jobs to k subsets, such that the total load of the subsets are as similar as possible.
// it's an approximate solution and performs much better than greedy policy generally.
// see https://en.wikipedia.org/wiki/Largest_differencing_method
func KarmarkarKarp(jobs []*JobEntity, k int) Partition {
	if k <= 0 || len(jobs) == 0 {
		return Partition{}
	}
	h := &PartitionHeap{}
	for _, job := range jobs {
		*h = append(*h, initPartition(job, k))
	}
	heap.Init(h)
	for h.Len() > 1 {
		p1 := heap.Pop(h).(Partition)
		p2 := heap.Pop(h).(Partition)
		p2.Merge(p1)
		heap.Push(h, p2)
	}
	return heap.Pop(h).(Partition)
}

type PartitionHeap []Partition

func (pq PartitionHeap) Len() int { return len(pq) }

func (pq PartitionHeap) Less(i, j int) bool {
	return pq[i].difference() > pq[j].difference()
}

func (pq PartitionHeap) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
}

func (pq *PartitionHeap) Push(x any) {
	*pq = append(*pq, x.(Partition))
}

func (pq *PartitionHeap) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	*pq = old[0 : n-1]
	return item
}

type Subset struct {
	Jobs      []*JobEntity
	totalLoad int64
}

func (s *Subset) Merge(other Subset) {
	s.Jobs = append(s.Jobs, other.Jobs...)
	s.totalLoad += other.totalLoad
}

type Partition struct {
	subsets []Subset
}

func (p *Partition) Subsets() []Subset {
	return p.subsets
}

func (p *Partition) difference() int64 {
	subsets := p.subsets
	if len(subsets) == 0 {
		return 0
	}
	return subsets[0].totalLoad - subsets[len(subsets)-1].totalLoad
}

func (p *Partition) Merge(q Partition) {
	var (
		si = p.subsets
		sj = q.subsets
		i  = 0
		j  = len(sj) - 1
	)
	for i < len(si) && j >= 0 {
		si[i].Merge(sj[j])
		i++
		j--
	}
	sort.SliceStable(p.subsets, func(i, j int) bool {
		return p.subsets[i].totalLoad > p.subsets[j].totalLoad
	})
}

func initPartition(job *JobEntity, k int) Partition {
	subsets := []Subset{{Jobs: []*JobEntity{job}, totalLoad: int64(job.Schedule.Load)}}
	for i := 1; i < k; i++ {
		subsets = append(subsets, Subset{})
	}
	return Partition{subsets: subsets}
}
