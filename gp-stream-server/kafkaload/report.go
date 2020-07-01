package kafkaload

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

// KReporter is an interface which has a Report method for kafka.
// the name Reporter has been occupied by Ginkgo :(
type KReporter interface {
	Report()
}

func Report(targetTable string, rowsInserted, rowsRejected int64, r KReporter) {
	gplog.Info("Target table: %v", targetTable)
	gplog.Info("Inserted %v rows", rowsInserted)
	gplog.Info("Rejected %v rows", rowsRejected)
	r.Report()
}
