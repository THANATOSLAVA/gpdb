package flow

import (
	"context"
	"fmt"
	"testing"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/stretchr/testify/assert"
)

var ctx = context.Background()

func ExampleValve() {
	valve := NewValve()
	data := []byte("hello, gpdb")
	var segNum int = 3

	goGetN(valve, segNum)
	fdata := format.NewTestFData(data)
	flowData := &DefaultFlowData{Data: []*format.FData{fdata}}
	valve.Put(ctx, flowData)
	valve.Close()
	<-valve.WaitNilCount(segNum)

	valve.TurnOn()
	goGetN(valve, segNum)
	data = []byte("hello, gpss")
	fdata = format.NewTestFData(data)
	flowData = &DefaultFlowData{Data: []*format.FData{fdata}}
	valve.Put(ctx, flowData)
	valve.Close()
	<-valve.WaitNilCount(segNum)

	valve.TurnOn()
	goGetN(valve, segNum)
	data = []byte("hello, valve")
	fdata = format.NewTestFData(data)
	flowData = &DefaultFlowData{Data: []*format.FData{fdata}}
	valve.Put(ctx, flowData)
	valve.Close()
	<-valve.WaitNilCount(segNum)
	// Output:
	// hello, gpdb
	// hello, gpss
	// hello, valve
}

// mock the segments' behaviour, get data from valve until got a nil data (EOF).
func goGetN(v *Valve, n int) {
	for i := 0; i < n; i++ {
		go func(j int) {
			for {
				data := v.Get(ctx)
				if nil == data {
					break
				}
				for _, b := range data.GetData() {
					fmt.Println(string(b.Bytes()))
				}
			}
		}(i)
	}
}

func TestIsDrained(t *testing.T) {
	v := NewValve()
	assert.False(t, v.IsDrained())
}

func init() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameFlow, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
