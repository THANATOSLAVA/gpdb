package kafkaload

// KReporter is an interface which has a Report method for kafka.
// the name Reporter has been occupied by Ginkgo :(
type KReporter interface {
	Report()
}

func (kj *KafkaJob) Report(targetTable string, rowsInserted, rowsRejected int64, r KReporter) {
	kj.Infof("Target table: %v", targetTable)
	kj.Infof("Inserted %v rows", rowsInserted)
	kj.Infof("Rejected %v rows", rowsRejected)
	r.Report()
}
