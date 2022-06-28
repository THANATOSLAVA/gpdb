package listener

import (
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

func TestIsEmpty(t *testing.T) {
	newPQ := NewSchedulePQ()
	ok := newPQ.IsEmpty()
	assert.Equal(t, ok, true)
	item := &ScheduleItem{
		JobID:    "1",
		Action:   "start",
		planTime: time.Now().Add(80 * time.Second),
	}
	newPQ.Enqueue(item)
	ok = newPQ.IsEmpty()
	assert.Equal(t, ok, false)
}

func TestEnqueue(t *testing.T) {
	newPQ := NewSchedulePQ()
	item := &ScheduleItem{
		JobID:    "1",
		Action:   "start",
		planTime: time.Now().Add(80 * time.Second),
	}
	newPQ.Enqueue(item)
	ok := newPQ.IsEmpty()
	assert.Equal(t, ok, false)
	assert.Equal(t, newPQ.Qsize(), 1)
}

func TestDequeue(t *testing.T) {
	newPQ := NewSchedulePQ()
	item := &ScheduleItem{
		JobID:    "1",
		Action:   "start",
		planTime: time.Now().Add(80 * time.Second),
	}
	newPQ.Enqueue(item)
	newPQ.Dequeue()
	ok := newPQ.IsEmpty()
	assert.Equal(t, ok, true)
	assert.Equal(t, newPQ.Qsize(), 0)
}

func TestRemoveIDfromPQ(t *testing.T) {
	newPQ := NewSchedulePQ()
	item := &ScheduleItem{
		JobID:    "1",
		Action:   "start",
		planTime: time.Now().Add(80 * time.Second),
	}
	newPQ.Enqueue(item)
	newPQ.Enqueue(item)
	newPQ.Enqueue(item)
	ok := newPQ.IsEmpty()
	assert.Equal(t, ok, false)
	assert.Equal(t, newPQ.Qsize(), 3)
	newPQ.removeIDfromPQ("1")
	ok = newPQ.IsEmpty()
	assert.Equal(t, ok, true)
	assert.Equal(t, newPQ.Qsize(), 0)

	item2 := &ScheduleItem{
		JobID:    "2",
		Action:   "start",
		planTime: time.Now().Add(10 * time.Second),
	}
	item3 := &ScheduleItem{
		JobID:    "3",
		Action:   "start",
		planTime: time.Now().Add(100 * time.Second),
	}
	newPQ.Enqueue(item2)
	newPQ.Enqueue(item2)
	newPQ.Enqueue(item)
	newPQ.Enqueue(item2)
	newPQ.Enqueue(item3)
	newPQ.Enqueue(item2)
	newPQ.Enqueue(item2)
	ok = newPQ.IsEmpty()
	assert.Equal(t, ok, false)
	newPQ.removeIDfromPQ("2")
	assert.Equal(t, newPQ.Qsize(), 2)
	value := newPQ.GetTop().JobID
	assert.Equal(t, value, "1")
}

func TestNewSchedulePQ(t *testing.T) {
	newPQ := NewSchedulePQ()
	item1 := &ScheduleItem{
		JobID:    "1",
		Action:   "start",
		planTime: time.Now().Add(20 * time.Second),
	}
	item2 := &ScheduleItem{
		JobID:    "1",
		Action:   "start",
		planTime: time.Now().Add(30 * time.Second),
	}
	item3 := &ScheduleItem{
		JobID:    "1",
		Action:   "start",
		planTime: time.Now().Add(10 * time.Second),
	}
	newPQ.Enqueue(item1)
	newPQ.Enqueue(item2)

	ok := newPQ.IsEmpty()
	assert.Equal(t, ok, false)
	assert.Equal(t, newPQ.Qsize(), 2)
	assert.Equal(t, newPQ.GetTop(), item1) // confirm small top heap by time

	newPQ.Dequeue()
	newPQ.Enqueue(item3)
	ok = newPQ.IsEmpty()
	assert.Equal(t, ok, false)
	assert.Equal(t, newPQ.Qsize(), 2)
	assert.Equal(t, newPQ.GetTop(), item3) // confirm small top heap by time
}
