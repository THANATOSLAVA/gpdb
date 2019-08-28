package flow

type FlowData interface {
	GetData() [][]byte
}

type DefaultFlowData struct {
	Data [][]byte
}

type KafkaFlowData struct {
	Data        [][]byte
	Offset      int64
	PartitionID int32
}

func (kafkaFlowData *KafkaFlowData) GetData() [][]byte {
	return kafkaFlowData.Data

}

func (flowData *DefaultFlowData) GetData() [][]byte {
	return flowData.Data

}

type PutFlow interface {
	Put(FlowData) int64
	AbortPut()
	Close()
}

type GetFlow interface {
	Reset()
	Get() FlowData
	AbortGet()
}
