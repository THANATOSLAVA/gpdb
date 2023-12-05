package listener_test

import (
	"strconv"
	"sync"
	"testing"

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
}
