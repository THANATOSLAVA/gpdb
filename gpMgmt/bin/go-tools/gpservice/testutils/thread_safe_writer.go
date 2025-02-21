package testutils

import (
	"bytes"
	"sync"
)

// ThreadSafeWriter is a custom thread-safe implementation of io.Writer.
type ThreadSafeWriter struct {
	mu     sync.RWMutex
	buffer bytes.Buffer
}

// Write implements the io.Writer interface in a thread-safe way.
func (tsw *ThreadSafeWriter) Write(p []byte) (n int, err error) {
	tsw.mu.Lock()
	defer tsw.mu.Unlock()

	n, err = tsw.buffer.Write(p)
	if err != nil {
		return n, err
	}

	return n, nil
}

func (tsw *ThreadSafeWriter) GetBytes() []byte {
	tsw.mu.RLock()
	defer tsw.mu.RUnlock()

	return tsw.buffer.Bytes()
}
