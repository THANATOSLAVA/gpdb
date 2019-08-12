package flow

import "testing"
import "time"
import "sync"

func putData() {
	batchSize := int64(0)
	interval := 0

	Flow := NewThrottle(batchSize, time.Duration(interval)*time.Millisecond, "test")
	Flow.Open()
	go func() {
		for {
			data := Flow.Get()
			if data == nil {
				break
			}
		}
	}()

	for i := 0; i < 1000; i++ {
		message := make([][]byte, 1000)
		Flow.Put(message)
	}
	Flow.Close()
	return
}

func multiplePutData() {
	var waitgroup sync.WaitGroup
	batchSize := int64(0)
	interval := 0

	Flow := NewThrottle(batchSize, time.Duration(interval)*time.Millisecond, "test")
	Flow.Open()
	go func() {
		for {
			data := Flow.Get()
			if data == nil {
				break
			}
		}
	}()

	for j := 0; j < 5; j++ {
		waitgroup.Add(1)
		go func() {
			for i := 0; i < 1000; i++ {
				message := make([][]byte, 1000)
				Flow.Put(message)
			}
			waitgroup.Done()
		}()
	}
	waitgroup.Wait()
	Flow.Close()
	return

}

func BenchmarkPutData(b *testing.B) {
	for i := 0; i < b.N; i++ {
		putData()
	}

}

func BenchmarkMultiplePutData(b *testing.B) {
	for i := 0; i < b.N; i++ {
		multiplePutData()
	}

}
