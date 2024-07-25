package kafkaload

import (
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

var _ flow.FlowData = (*KafkaFlowData)(nil)

type KafkaFlowData struct {
	flow.DefaultFlowData
	Offset      int64
	PartitionID int32
	Topic       string
	Aligned     bool
}

func NewKafkaFlowData(data []*format.FData) *KafkaFlowData {
	dfd := flow.NewDefaultFlowData(data)
	return &KafkaFlowData{DefaultFlowData: *dfd}
}

func (kfd *KafkaFlowData) WithOffset(offset int64) *KafkaFlowData {
	kfd.Offset = offset
	return kfd
}

func (kfd *KafkaFlowData) WithPartitionId(partitionId int32) *KafkaFlowData {
	kfd.PartitionID = partitionId
	return kfd
}

func (kfd *KafkaFlowData) WithTopic(topic string) *KafkaFlowData {
	kfd.Topic = topic
	return kfd
}

func (kfd *KafkaFlowData) WithAligned(aligned bool) *KafkaFlowData {
	kfd.Aligned = aligned
	return kfd
}

// KafkaDataInfo contains information without key,value of message
// KafkaFlowData is managed by pool to save memory and need to be put
// back after sent out. At the same time we also need to record length
// of each message and offset for history record, thus create a race
// condition when process KafkaFlowData as metadata. Use separate struct
// for metadata process need to avoid this issue.
type KafkaDataInfo struct {
	MessageSize []int
	Offset      int64
	PartitionID int32
	Topic       string
	Aligned     bool
}

func (kfd *KafkaFlowData) GetInfo() KafkaDataInfo {
	sizes := make([]int, len(kfd.GetData()))
	for i, s := range kfd.GetData() {
		sizes[i] = s.Len()
	}
	return KafkaDataInfo{
		MessageSize: sizes,
		Offset:      kfd.Offset,
		PartitionID: kfd.PartitionID,
		Aligned:     kfd.Aligned,
	}
}
