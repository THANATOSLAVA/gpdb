package trigger_test

import (
	"sync"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/trigger"
)

func TestTrigger(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Trigger Suite")
}

var _ = Describe("trigger test", func() {
	It("normal trigger", func() {
		e := trigger.NewTrigger(false)
		Expect(e.Get()).To(BeFalse())
		c1 := e.Listen()
		Expect(c1).ToNot(BeNil())
		Expect(e.Reset()).To(BeFalse())
		Expect(e.Set()).To(BeTrue())
		Expect(e.Set()).To(BeFalse()) // Set second time is false
		<-c1
		Expect(e.Get()).To(BeTrue())
		Expect(e.Reset()).To(BeTrue())
		Expect(e.Reset()).To(BeFalse()) // Reset second time is false
		Expect(e.Get()).To(BeFalse())
		c2 := e.Listen()
		Expect(c1).NotTo(Equal(c2))
		e.Set()
		<-c2
		e.Close()
	})

	It("wait trigger concurrently", func() {
		e := trigger.NewTrigger(false)
		g := sync.WaitGroup{}
		for i := 0; i < 5; i++ {
			g.Add(1)
			go func() {
				<-e.Listen()
				g.Done()
			}()
		}

		c := make(chan struct{})
		go func() {
			g.Wait()
			c <- struct{}{}
		}()
		e.Reset()
		time.Sleep(time.Millisecond * 100)
		e.Set()
		select {
		case <-c:
			break
		case <-time.After(time.Second * 5):
			Fail("timeout")
		}
	})

	It("reset trigger", func() {
		e := trigger.NewTrigger(true)
		select {
		case <-e.Listen():
			break
		case <-time.After(time.Second):
			Fail("should return immediately")
		}

		e.Reset()
		select {
		case <-e.Listen():
			Fail("should wait")
		case <-time.After(time.Second):
			break
		}
		e.Set()
		select {
		case <-e.Listen():
			break
		case <-time.After(time.Second):
			Fail("should return immediately")
		}
	})
})
