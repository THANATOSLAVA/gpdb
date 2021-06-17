package flow

import (
	"context"
	"sync"
)

var valveCtx = context.Background()

// ValveFlow put and get from flow which can be closed and turned on multiple times.
type ValveFlow interface {
	GetFlow
	PutFlow
	TurnOn()
}

// Valve is an implementation of flow which controls the data like a valve.
//
//
// valve is open:
// put_1 -> ... put_n-> [] -> get_1 -> ... get_n->
// valve is closed:
// nil_data ... -> [] -> get_1 -> ... get_n->
//
// 1.valve is open:
//  Get will block if valve is empty.
//  Put will block if valve is full.
//
// 2.valve is closed:
//  Get will get nil data if valve is empty.
//  Put will fail(return -1 from Put function).
//
// func Close() will send a signal to Valve that tell the receiver
// that there will be nil data continously after all real data are received.
// In other words, Valve is never realy closed or drained.
//
// see more details in ExampleValve() test.
// example:
// v := NewValve()
// v.Put('d0')
// v.Put('d1')
// v.Get() returns 'd0'
// v.Get() returns 'd1'
//
// v.Close()
// v.Get() returns nil
// v.Get() returns nil
// v.Get() returns nil
// v.Put('d2') failed, returns -1
//
// v.TurnOn()
// v.Get() will block until there is data
// v.Put('d3') success, and the previous v.Get() will get 'd3'
type Valve struct {
	mu         *sync.Mutex
	on         bool
	currentR   *request
	pCh        chan *request
	gCh        chan *request
	notifyOpen chan struct{}
	// used to judge how many times the Get return nil after valve is closed
	nilCountCh chan struct{}
}

func NewValve() *Valve {
	v := &Valve{
		mu:         &sync.Mutex{},
		pCh:        make(chan *request),
		gCh:        make(chan *request),
		nilCountCh: make(chan struct{}),
		notifyOpen: make(chan struct{}, 1),
		on:         true,
	}
	v.run()
	return v
}

// TurnOn valve.
func (v *Valve) TurnOn() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.on {
		return
	}
	v.on = true
	v.notifyOpen <- struct{}{}
}

// Close valve
func (v *Valve) Close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.on {
		return
	}
	v.on = false
	go func() {
		for {
			select {
			case <-v.notifyOpen:
				// stop send nil
				return
			case v.pCh <- newNilRequest():
				v.goCountNil() // nil count
			}
		}
	}()
}

// Put data to valve.
// Will block if valve is open and full.
// Will return -1 (fail to put) if valve is closed.
func (v *Valve) Put(ctx context.Context, data FlowData) int64 {
	if !v.isOn() {
		return -1
	}
	request := newRequest(ctx)
	go func() {
		v.pCh <- request
	}()
	select {
	case <-ctx.Done():
		return -1
	case request.ch <- data:
		return int64(len(data.GetData()))
	}
}

// Get will block until the  there is data returned from valve
// nil data means valve is closed and valve will return nil continously
// until vlave is reopen.
func (v *Valve) Get(ctx context.Context) FlowData {
	request := newRequest(ctx)
	go func() {
		v.gCh <- request
	}()
	select {
	case <-ctx.Done():
		return nil
	case data := <-request.ch:
		return data
	}
}

// IsDrained returns true if valve is drained, valve is nerver drained.
func (v *Valve) IsDrained() bool {
	// Valve is never drained.
	return false
}

// WaitNilCount counts the nil data from valve after it is closed.
// blocks until the nil number >= count
func (v *Valve) WaitNilCount(count int) <-chan struct{} {
	done := make(chan struct{})
	var num int
	go func() {
		for range v.nilCountCh {
			num++
			if num >= count {
				close(done)
				return
			}
		}
	}()
	return done
}

func (v *Valve) isOn() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.on
}

// will block until finish(ctx is done or send/get data successfully)
func (v *Valve) run() {
	go func() {
		for {
			select {
			case pReq := <-v.pCh:
				v.currentR = pReq
				v.waitG()
			case gReq := <-v.gCh:
				v.currentR = gReq
				v.waitP()
			}
		}
	}()
}

// wait for Get
func (v *Valve) waitG() {
	pCtx := v.currentR.ctx
	select {
	case gReq := <-v.gCh:
		ctx, canl := composeCtx(pCtx, gReq.ctx)
		defer canl()
		select {
		case <-ctx.Done():
			return
		case gReq.ch <- <-v.currentR.ch:
			// send data
			return
		}
	case <-pCtx.Done():
		// skip, next one
		return
	}
}

// wait for Put
func (v *Valve) waitP() {
	gCtx := v.currentR.ctx
	select {
	case pReq := <-v.pCh:
		ctx, canl := composeCtx(gCtx, pReq.ctx)
		defer canl()
		select {
		case <-ctx.Done():
			return
		case v.currentR.ch <- <-pReq.ch:
			//send data
			return
		}
	case <-gCtx.Done():
		// skip, next one
		return
	}
}

func (v *Valve) goCountNil() {
	go func() {
		v.nilCountCh <- struct{}{}
	}()
}

// request is the get/put request type
// ctx is used to drop or recover data
type request struct {
	ch  chan FlowData
	ctx context.Context
}

func newRequest(ctx context.Context) *request {
	return &request{
		ch:  make(chan FlowData),
		ctx: ctx,
	}
}

func newNilRequest() *request {
	r := &request{
		ctx: valveCtx,
		ch:  make(chan FlowData),
	}
	close(r.ch)
	return r
}

func composeCtx(ctxs ...context.Context) (context.Context, context.CancelFunc) {
	var ctx context.Context
	var canl context.CancelFunc
	for _, c := range ctxs {
		ctx, canl = context.WithCancel(c)
	}
	return ctx, canl
}
