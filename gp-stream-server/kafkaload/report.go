package kafkaload

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

func Report(targetTable string, rowsInserted, rowsRejected int64, progress Progress) {
	gplog.Info("Target table: %v", targetTable)
	gplog.Info("Inserted %v rows", rowsInserted)
	gplog.Info("Rejected %v rows", rowsRejected)
	progress.Report()
}
