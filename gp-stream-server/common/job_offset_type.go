package common

import (
	"errors"

	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// JobOffsetType
const (
	// JobOffsetTypeNothing means no force offset
	JobOffsetTypeNothing = iota
	// JobOffsetTypeFromEarliest  means reset offset from earliest history
	JobOffsetTypeFromEarliest
	// JobOffsetTypeFromLatest means reset offset from latest history
	JobOffsetTypeFromLatest
	// JobOffsetTypeFromTimestamp means reset from a specific timesatmp that it can be tranformed to a offset which is accepted by the Reader
	JobOffsetTypeFromTimestamp
)

var errInvalidResetOption = errors.New("Invalid reset option")

// GetOffsetFromStartRequest fetchs type and value from start request.
func GetOffsetFromStartRequest(request *jobapi.StartJobRequest) (typ int, value string, err error) {
	defer func() { err = util.ErrWrapf(err, "GetOffsetFromStartRequest failed") }()
	k := getExtraOptionKafka(request)
	if nil == k {
		return
	}
	reset := k.GetKafkaReset()
	if nil == reset {
		return
	}
	r := reset.GetUnit()
	if x, ok := r.(*jobapi.KafkaReset_Earliest); ok && x.Earliest {
		typ = JobOffsetTypeFromEarliest
	} else if x, ok := r.(*jobapi.KafkaReset_Latest); ok && x.Latest {
		typ = JobOffsetTypeFromLatest
	} else if x, ok := r.(*jobapi.KafkaReset_Timestamp); ok && "" != x.Timestamp {
		typ = JobOffsetTypeFromTimestamp
		value = x.Timestamp
	} else {
		err = errInvalidResetOption
	}
	return
}

// GetQeofFromStartRequest fetch qeof from start request.
func GetQeofFromStartRequest(request *jobapi.StartJobRequest) (qeof bool) {
	k := getExtraOptionKafka(request)
	if nil == k {
		return
	}
	qeof = k.GetQuitAtEof()
	return
}

func getExtraOptionKafka(request *jobapi.StartJobRequest) *jobapi.KafkaSourceExtraOption {
	if eop := request.GetExtraOption(); nil != eop {
		return eop.GetKafka()
	}
	return nil
}
