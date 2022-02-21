package common

import (
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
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
func GetOffsetFromStartRequest(request *api.StartJobRequest) (typ int, value string) {
	k := GetExtraOptionKafka(request)
	if nil == k {
		return
	}
	reset := k.GetKafkaReset()
	if nil == reset {
		return
	}
	r := reset.GetUnit()
	if x, ok := r.(*api.KafkaReset_Earliest); ok && x.Earliest {
		typ = JobOffsetTypeFromEarliest
	} else if x, ok := r.(*api.KafkaReset_Latest); ok && x.Latest {
		typ = JobOffsetTypeFromLatest
	} else if x, ok := r.(*api.KafkaReset_Timestamp); ok && "" != x.Timestamp {
		typ = JobOffsetTypeFromTimestamp
		value = x.Timestamp
	}
	return
}

// GetQeofFromStartRequest fetch qeof from start request.
func GetQeofFromStartRequest(request *api.StartJobRequest) (qeof bool) {
	k := GetExtraOptionKafka(request)
	if nil == k {
		return
	}
	qeof = k.GetQuitAtEof()
	return
}

// GetSkipExplain fetch skip explain from start request.
func GetSkipExplain(request *api.StartJobRequest) (skipEx bool) {
	if eop := request.GetExtraOption(); nil != eop {
		skipEx = eop.GetSkipExplain()
	}
	return
}

// GetExtraOptionKafka returns extra option of kafka
func GetExtraOptionKafka(request *api.StartJobRequest) *api.KafkaSourceExtraOption {
	if eop := request.GetExtraOption(); nil != eop {
		return eop.GetKafka()
	}
	return nil
}
