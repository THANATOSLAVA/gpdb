package flow

import (
	"context"

	"github.com/pivotal/gp-stream-server/kafkaload/format"
)

type FlowData interface {
	GetData() []*format.FData
}

type DefaultFlowData struct {
	Data []*format.FData
}

type KafkaFlowData struct {
	Data        []*format.FData
	Offset      int64
	PartitionID int32
}

func (kafkaFlowData *KafkaFlowData) GetData() []*format.FData {
	return kafkaFlowData.Data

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
	AddFlow(prefix string, key string, flow GetFlow)
	GetFlow(fullkey string) GetFlow
	DeleteFlow(prefix string, key string)
}
