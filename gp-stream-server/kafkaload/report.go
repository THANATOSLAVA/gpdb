package kafkaload

import gpss "github.com/pivotal/gp-stream-server"

// KReporter is an interface which has a Report method for kafka.
// the name Reporter has been occupied by Ginkgo :(
type KReporter interface {
	Report()
}

func (kj *KafkaJob) Report(targetTable string, rowsInserted, rowsRejected int64, r KReporter) {
	gpss.Glogger.Infof("Target table: %v", targetTable)
	gpss.Glogger.Infof("Inserted %v rows", rowsInserted)
	gpss.Glogger.Infof("Rejected %v rows", rowsRejected)
	r.Report()
}
