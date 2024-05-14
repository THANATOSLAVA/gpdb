package kafkaload

import "github.com/pivotal/gp-stream-server/server/loader/common"

func (kj *KafkaJob) Report(targetTable string, rowsInserted, rowsRejected int64, r common.KReporter) {
	kj.Infof("Target table: %v", targetTable)
	kj.Infof("Inserted %v rows", rowsInserted)
	kj.Infof("Rejected %v rows", rowsRejected)
	r.Report()
}
