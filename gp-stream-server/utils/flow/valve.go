package flow

import (
	"context"
)

// ValveFlow put and get from flow which can be closed and turned on multiple times.
type ValveFlow interface {
	GetFlow
	PutFlow
	TurnOn()
}

// Valve is an implementation of flow which controls the data like a valve.
// put -> [....[data]....[data]....] -> get
// Valve is never realy closed.
// func Close() will send a signal to Valve that tell the receiver there is no
// more data in current batch flow.
type Valve struct {
	pipe chan FlowData
}

func NewValve() *Valve {
	return &Valve{
		pipe: make(chan FlowData),
	}
}

// Get will block until the data is returned from valve, returning nil means valve is off.
func (v *Valve) Get(ctx context.Context) FlowData {
	select {
	case <-ctx.Done():
		return nil
	case data := <-v.pipe:
		return data
	}
}

// IsDrained returns true if valve is drained
func (v *Valve) IsDrained() bool {
	// Valve is never drained.
	return false
}

// Put data to valve.
func (v *Valve) Put(ctx context.Context, data FlowData) int64 {
	select {
	case v.pipe <- data:
		return int64(len(data.GetData()))
	case <-ctx.Done():
		return -1
	}
}

// close valve.
func (v *Valve) Close() {
	close(v.pipe)
}

// TurnOn valve.
// It should be called after valve is drained and no need to Get.
func (v *Valve) TurnOn() {
	v.pipe = make(chan FlowData)
}
