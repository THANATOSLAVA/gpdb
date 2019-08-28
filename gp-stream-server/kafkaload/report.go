package kafkaload

import (
	"fmt"
	"runtime"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
)

func GPKafkaLogPrefix(level string) string {
	logTimestamp := operating.System.Now().Format("20060102:15:04:05.000")
	frameCount := 3
	_, file, line, ok := runtime.Caller(frameCount)

	if ok && DebugPort > 0 {
		for file[len(file)-8:] == "gplog.go" {
			// Skip this frame if it's still in gplog library.
			// We want the first frame that calls gplog functions.
			frameCount++
			_, file, line, ok = runtime.Caller(frameCount)
		}
		return fmt.Sprintf("%s %s %s:%v: ", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpkafkaload"), level), file, line)
	}
	return fmt.Sprintf("%s %s", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpkafkaload"), level))
}

func Report(targetTable string, rowsInserted, rowsRejected int64, progress Progress) {
	gplog.Info("Target table: %v", targetTable)
	gplog.Info("Inserted %v rows", rowsInserted)
	gplog.Info("Rejected %v rows", rowsRejected)
	progress.Report()
}
