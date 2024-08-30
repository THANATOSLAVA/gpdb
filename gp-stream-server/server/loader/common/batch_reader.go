package common

import (
	"context"
	"time"

	"github.com/pivotal/gp-stream-server/server/format"
)

type Message struct {
	Data      *format.FData
	Partition string
	Offset    int64
}

type BatchReader struct {
	pollSize    int
	pollTimeout time.Duration
	ch          chan Message
}

// Read will poll messages from ch,
// it will block until pollSize or pollTimeout is reached and return polled messages,
// the return value finished indicates if there are more messages to poll
func (r *BatchReader) Read(ctx context.Context, afterRead func(message Message)) (messages []*format.FData, finished bool) {
	var (
		ch       = r.ch
		pollSize = r.pollSize
		count    = 0
		until    = time.NewTimer(r.pollTimeout)
	)
	defer until.Stop()
	for {
		select {
		case message, ok := <-ch:
			if ok {
				messages = append(messages, message.Data)
				afterRead(message)
				count++
				if count >= pollSize {
					// poll size reached, but reader is not finished
					return messages, false
				}
			} else {
				// ch is closed, reader is finished
				return messages, true
			}
		case <-until.C:
			// poll timeout, but reader is not finished
			return messages, false
		case <-ctx.Done():
			// reader is finished
			return messages, true
		}
	}
}

func NewBatchReader(pollSize int, pollTimeout time.Duration, ch chan Message) *BatchReader {
	return &BatchReader{
		pollSize:    pollSize,
		pollTimeout: pollTimeout,
		ch:          ch,
	}
}
