package kafkaload

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
)

func GPKafkaLogPrefix(level string) string {
	logTimestamp := operating.System.Now().Format("20060102:15:04:05.000")
	frameCount := 3
	_, file, line, ok := runtime.Caller(frameCount)

	if ok {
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

func ParseErrorMessage(errStr string) string {
	errLevelStr := "[CRITICAL]:-"
	headerIndex := strings.Index(errStr, errLevelStr)
	if headerIndex == -1 {
		return errStr
	}
	return errStr[headerIndex+len(errLevelStr):]
}
