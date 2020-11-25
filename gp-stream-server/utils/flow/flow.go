package flow

import (
	"context"

	"github.com/pivotal/gp-stream-server/server/format"
)

type FlowData interface {
	GetData() []*format.FData
}

type DefaultFlowData struct {
	Data []*format.FData
}

func (flowData *DefaultFlowData) GetData() []*format.FData {
	return flowData.Data
}

type PutFlow interface {
	Put(FlowData, context.Context) int64
	Close()
}

type GetFlow interface {
	Get(context.Context) FlowData
	IsDrained() bool
}

type FlowManager interface {
	Add(prefix string, key string, flow GetFlow)
	Get(fullkey string) GetFlow
	Delete(prefix string, key string)
}
