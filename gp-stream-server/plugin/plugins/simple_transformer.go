package main

/**
This is a simple transformer plugin implementation, it's used mainly for e2e tests.
The transformer accepts data like {"A":2,"B":1} as input, and takes operator from properties,
if operator=="+", it puts C=A+B back.
if operator=='-', it puts C=A-B back.
otherwise, an error occurs
*/
import (
	"encoding/json"
	"errors"
	common "github.com/greenplum-db/gp-stream-server-plugin"
	"github.com/greenplum-db/gp-stream-server-plugin/transformer"
	"sync/atomic"
)

// UnsupportedOpError is thrown when op is unsupported
// nolint
var UnsupportedOpError = errors.New("simple transformer error: unsupported op")

// InitMethodUnexpectedInvoked is thrown when SimpleTransformOnInit is invoked 0 or multi times
// nolint
var InitMethodUnexpectedInvoked = errors.New("init method is invoked 0 or multi times")

// initTimes records the count which init method is invoked
// nolint
var initTimes int32 = 0

// nolint
var name string

// nolint
type record struct {
	A int
	B int
	C int
}

// SimpleTransformOnInit is invoked when plugin is loaded
// nolint
func SimpleTransformOnInit(ctx common.BaseContext) error {
	atomic.AddInt32(&initTimes, 1)
	properties := ctx.GetProperties()
	name = properties["name"]
	simulateInitError := properties["simulate-init-error"]
	ctx.GetLogger().Infof("plugin:%s init start...", name)
	// do some init work...
	if simulateInitError == "true" {
		// simulate an error
		ctx.GetLogger().Errorf("plugin:%s init error", name)
		return transformer.ErrorTransformerInit
	} else {
		ctx.GetLogger().Infof("plugin:%s init finished", name)
		return nil
	}
}

// SimpleTransform is invoked every message arrived
// nolint
func SimpleTransform(ctx transformer.TransformContext) {
	// whenever InitTimes!=1, report an error, this is a check to ensure SimpleTransformOnInit is invoked exactly once
	if atomic.LoadInt32(&initTimes) != 1 {
		ctx.SetTransformStatus(transformer.TransformStatusError)
		ctx.SetError(InitMethodUnexpectedInvoked)
		return
	}
	logger := ctx.GetLogger()
	logger.Infof("start to transform using %s", name)

	properties := ctx.GetProperties()
	op := properties["op"]
	errorIf := properties["error"]

	input := ctx.GetInput()

	r := &record{}
	err := json.Unmarshal(input, r)
	if err != nil {
		if errorIf == "reject" {
			ctx.SetTransformStatus(transformer.TransformStatusReject)
		} else {
			ctx.SetTransformStatus(transformer.TransformStatusError)
		}
		return
	}

	if op == "+" || op == "-" {
		if op == "+" {
			r.C = r.A + r.B
		} else {
			r.C = r.A - r.B
		}
		output, _ := json.Marshal(r)
		ctx.SetOutput(output)
		ctx.SetTransformStatus(transformer.TransformStatusAccept)
	} else {
		ctx.SetError(UnsupportedOpError)
		if errorIf == "reject" {
			ctx.SetTransformStatus(transformer.TransformStatusReject)
		} else {
			ctx.SetTransformStatus(transformer.TransformStatusError)
		}
	}
	logger.Infof("finished to transform using %s", name)
}
