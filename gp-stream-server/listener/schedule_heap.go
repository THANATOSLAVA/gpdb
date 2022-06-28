package listener

import (
	"container/heap"
	"sync"
	"time"
)

// ScheduleItem: the job with [JobID] will [Action] at [plantime]
type ScheduleItem struct {
	JobID    string
	Action   string
	planTime time.Time
	index    int
	Options  interface{}
}

// SchedulePQ means SchedulePriorityQueue
type SchedulePQ struct {
	pqItems []*ScheduleItem
	mu      *sync.Mutex
}

// NewSchedulePQ is applied to generate SchedulePQ
func NewSchedulePQ() *SchedulePQ {
	pq := &SchedulePQ{mu: new(sync.Mutex)}
	heap.Init(pq)
	return pq
}

// Enqueue push an item into PriorityQueue
func (pq *SchedulePQ) Enqueue(item *ScheduleItem) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	heap.Push(pq, item)
}

// GetTop return fisrt item, but not delete
func (pq SchedulePQ) GetTop() (item *ScheduleItem) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	if len(pq.pqItems) > 0 {
		item := pq.pqItems[0]
		return item
	}
	return nil
}

// Dequeue return and delete the top item from PriorityQueue
func (pq *SchedulePQ) Dequeue() (interface{}, bool) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	if len(pq.pqItems) > 0 {
		item := heap.Pop(pq)
		return item, true
	}
	return nil, false
}

// IsEmpty: if the PriorityQueue is empyt, return false
func (pq *SchedulePQ) IsEmpty() bool {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	return !(len(pq.pqItems) > 0)
}

// Qsize return the len of PriorityQueue
func (pq SchedulePQ) Qsize() int {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	return len(pq.pqItems)
}

// bind heap Len
func (pq SchedulePQ) Len() int {
	return len(pq.pqItems)
}

// bind heap Less
func (pq SchedulePQ) Less(i, j int) bool {
	return pq.pqItems[i].planTime.Before(pq.pqItems[j].planTime)
}

// bing heap swap
func (pq SchedulePQ) Swap(i, j int) {
	pq.pqItems[i], pq.pqItems[j] = pq.pqItems[j], pq.pqItems[i]
	pq.pqItems[i].index, pq.pqItems[j].index = i, j
}

// bind heap put, index = -1 means the item is out of PriorityQueue
func (pq *SchedulePQ) Pop() interface{} {
	old := *pq
	n := len(old.pqItems)
	item := old.pqItems[n-1]
	pq.pqItems = old.pqItems[0 : n-1]
	item.index = -1
	return item
}

// bind heap push
func (pq *SchedulePQ) Push(x interface{}) {
	item := x.(*ScheduleItem)
	item.index = len(pq.pqItems)
	pq.pqItems = append(pq.pqItems, item)
	heap.Fix(pq, item.index)
}

func (pq *SchedulePQ) removeIDfromPQ(jobID string) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	for i := 0; i < pq.Len(); i++ {
		if pq.pqItems[i].JobID == jobID {
			heap.Remove(pq, i)
			i--
		}
	}
}
