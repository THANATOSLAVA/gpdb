package common

import (
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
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

// GetOffsetFromStartRequest fetchs type and value from start request.
func GetOffsetFromStartRequest(request *jobapi.StartJobRequest) (typ int, value string) {
	k := GetExtraOptionKafka(request)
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
	}
	return
}

// GetQeofFromStartRequest fetch qeof from start request.
func GetQeofFromStartRequest(request *jobapi.StartJobRequest) (qeof bool) {
	k := GetExtraOptionKafka(request)
	if nil == k {
		return
	}
	qeof = k.GetQuitAtEof()
	return
}

// GetExtraOptionKafka returns kafka extra option.
func GetExtraOptionKafka(request *jobapi.StartJobRequest) *jobapi.KafkaSourceExtraOption {
	if eop := request.GetExtraOption(); nil != eop {
		return eop.GetKafka()
	}
	return nil
}
