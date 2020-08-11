package common

import (
	"fmt"
	"regexp"
)

// This error message is returned by function SubmitJob if there is
// a same configed running job
const (
	ConflictingJobErrMsg = "CONFLICTING_RUNNING_JOBID"
)

// FormatConflictingJobErr is used by gpkafka server SubmitJob function
// to formart the error meesage with conflictiing running job ID
// use jobID instead of job name, because jobName may contain special char
func FormatConflictingJobErr(jobID string) string {
	return fmt.Sprintf(" %s:%s ", ConflictingJobErrMsg, jobID)
}

// GetConflictingJobID is used by gpsscli to extract the conflicting
// running job id from the error message
func GetConflictingJobID(errMsg string) (jobID string, ok bool) {
	prefix := ConflictingJobErrMsg + ":"
	reg, _ := regexp.Compile(fmt.Sprintf("%s([0-9a-fA-F]+)", prefix))
	index := reg.FindStringIndex(errMsg)
	if index == nil {
		return
	}
	jobID = errMsg[index[0]+len(prefix) : index[1]]
	ok = true
	return
}
