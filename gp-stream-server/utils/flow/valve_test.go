package flow

import (
	"context"
	"fmt"
	"sync"

	"github.com/pivotal/gp-stream-server/server/format"
)

var ctx = context.Background()

func Example() {
	valve := NewValve()
	var done <-chan struct{}
	done = goGetN(valve, 3)
	data := []byte("12345")
	fdata := format.NewTestFData(data)
	flowData := &DefaultFlowData{Data: []*format.FData{fdata}}
	valve.Put(ctx, flowData)
	valve.Close()
	<-done

	valve.TurnOn()
	done = goGetN(valve, 3)
	data = []byte("hello, gpss")
	fdata = format.NewTestFData(data)
	flowData = &DefaultFlowData{Data: []*format.FData{fdata}}
	valve.Put(ctx, flowData)
	valve.Close()
	<-done
	// Output:
	// 12345
	// hello, gpss
}

func goGetN(v *Valve, n int) <-chan struct{} {
	done := make(chan struct{})
	wg := sync.WaitGroup{}
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(j int) {
			defer wg.Done()
			data := v.Get(ctx)
			if nil == data {
				return
			}
			for _, b := range data.GetData() {
				fmt.Println(string(b.Bytes()))
			}
		}(i)
	}
	go func() {
		wg.Wait()
		done <- struct{}{}
	}()
	return done
}
