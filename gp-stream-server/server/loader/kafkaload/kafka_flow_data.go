package kafkaload

import "github.com/pivotal/gp-stream-server/server/format"

type KafkaFlowData struct {
	Data        []*format.FData
	Offset      int64
	PartitionID int32
}

func (kafkaFlowData *KafkaFlowData) GetData() []*format.FData {
	return kafkaFlowData.Data

}
