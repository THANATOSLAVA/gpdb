package listener_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/listener"

	"github.com/pivotal/gp-stream-server/event"
	"github.com/stretchr/testify/assert"
)

func TestNotifier_Handle(t *testing.T) {
	notifier, err := listener.NewNotifier()
	assert.NoError(t, err)
	wg := &sync.WaitGroup{}

	var nevent = 8
	var ebit = 1<<nevent - 1
	var bufferSize = 256
	events := make([]event.StatusEvent, nevent)
	for i := 0; i < nevent; i++ {
		ii := strconv.Itoa(1 << i)
		events[i] = event.StatusEvent{
			JobID: ii,
		}
	}

	var consume = func(ch <-chan event.StatusEvent) {
		defer wg.Done()
		var count int
		for e := range ch {
			bit, _ := strconv.Atoi(e.JobID)
			count |= bit
			if count >= ebit {
				break
			}
		}
		assert.Equal(t, count, ebit)
	}

	var consumeBuffer = func(ch <-chan event.StatusEvent) {
		defer wg.Done()
		var count int
		for range ch {
			count += 1
			if count == bufferSize {
				break
			}
		}
		assert.Equal(t, count, bufferSize)
	}

	var nfork = 10
	wg.Add(nfork)
	var forkers = make([]chan event.StatusEvent, nfork)
	for i := 0; i < nfork; i++ {
		ch := notifier.Fork()
		forkers[i] = ch
		go consume(ch)
	}

	for i, e := range events {
		ii := "case " + strconv.Itoa(i)
		t.Run(ii, func(t *testing.T) {
			notifier.Handle(e)
		})
	}
	wg.Wait()
	for i := 0; i < nfork; i++ {
		notifier.Unfork(forkers[i])
	}

	nfork = 10
	wg.Add(nfork)
	forkers = make([]chan event.StatusEvent, nfork)
	for i := 0; i < nfork; i++ {
		ch := notifier.Fork()
		forkers[i] = ch
	}

	for i := 0; i < bufferSize+1; i++ {
		ii := "case " + strconv.Itoa(i)
		e := event.StatusEvent{
			JobID: ii,
		}
		t.Run(ii, func(t *testing.T) {
			notifier.Handle(e)
		})
	}
	// notifier.Handle sends events to the pipeline asynchronously.
	// In order to ensure that the event is completely sent before calling the function consumeBuffer,
	// we need to wait here for 3s.
	time.Sleep(time.Second * 3)
	for i := 0; i < nfork; i++ {
		go consumeBuffer(forkers[i])
	}
	wg.Wait()
	for i := 0; i < nfork; i++ {
		notifier.Unfork(forkers[i])
	}
}
