package hub

import (
	"context"
	"errors"
	"sync"

	"github.com/greenplum-db/gpdb/gpservice/idl"
)

// errCollector is a concurrency-safe error accumulator used when multiple
// goroutines may produce errors independently.
type errCollector struct {
	mu   sync.Mutex
	errs []error
}

func (c *errCollector) add(err error) {
	c.mu.Lock()
	c.errs = append(c.errs, err)
	c.mu.Unlock()
}

func (c *errCollector) join() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return errors.Join(c.errs...)
}

func (c *errCollector) slice() []error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.errs
}

// fanOutConcurrent runs fn concurrently for every item in items.
// It returns a joined error from all goroutines.
// ctx cancellation is respected: goroutines that observe a cancelled context exit early.
func fanOutConcurrent[T any](ctx context.Context, items []T, fn func(T) error) error {
	var wg sync.WaitGroup
	ec := &errCollector{}

	for _, item := range items {
		wg.Add(1)
		go func(item T) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			if err := fn(item); err != nil {
				ec.add(err)
			}
		}(item)
	}

	wg.Wait()
	return ec.join()
}

// groupSegmentsByHost returns a map from hostname to the segments on that host.
func groupSegmentsByHost(segs []*idl.Segment) map[string][]*idl.Segment {
	m := make(map[string][]*idl.Segment)
	for _, s := range segs {
		m[s.HostName] = append(m[s.HostName], s)
	}
	return m
}
