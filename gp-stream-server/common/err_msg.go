package common

import (
	"fmt"
	"strings"
)

// This error message is returned by function SubmitJob if there is
// a same configed running job
const (
	ConflictingJobErrMsg = "CONFLICTING_RUNNING_JOB_NAME"
)

// This function is used by gpkafka server SubmitJob function
// to formart the error meesage with conflictiing running job name
func FormatConflictingJobErr(jobName string) string {
	//job name ends with " "
	//suppose there is no blank space in jobName
	return fmt.Sprintf(" %s:%s ", ConflictingJobErrMsg, jobName)
}

// This function is used by gpsscli to extract the conflicting
// running job id from the error message
func GetConflictingJobName(errMsg string) (jobName string, ok bool) {
	prefixStart := strings.Index(errMsg, ConflictingJobErrMsg)
	if prefixStart < 0 {
		return
	}
	//including the :
	jobNameStart := prefixStart + len(ConflictingJobErrMsg) + 1
	// No jobName after the prefix
	if jobNameStart >= len(errMsg)-1 {
		return
	}
	//job name ends with " "
	jobNameEnd := strings.Index(errMsg[jobNameStart:], " ")

	//jobNameEnd: -1 means no " " found, jobNameEnd: 0 means jobName is empty
	if jobNameEnd <= 0 {
		return
	}
	jobNameEnd += jobNameStart
	jobName = errMsg[jobNameStart:jobNameEnd]
	ok = true
	return
}
