package kafkaload

import (
	"github.com/pivotal/gp-stream-server/server/format"
)

type KafkaFlowData struct {
	Data        []*format.FData
	Offset      int64
	PartitionID int32
	Topic       string
	Aligned     bool
}

// KafkaFlowDataInfo contains information without key,value of message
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

func (kfd *KafkaFlowData) GetData() []*format.FData {
	return kfd.Data
}

func (kfd *KafkaFlowData) GetInfo() KafkaDataInfo {
	sizes := make([]int, len(kfd.Data))
	for i, s := range kfd.Data {
		sizes[i] = s.Len()
	}
	return KafkaDataInfo{
		MessageSize: sizes,
		Offset:      kfd.Offset,
		PartitionID: kfd.PartitionID,
		Aligned:     kfd.Aligned,
	}
}
