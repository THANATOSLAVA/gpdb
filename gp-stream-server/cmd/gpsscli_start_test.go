package cmd

import (
	"reflect"
	"testing"

	"github.com/pivotal/gp-stream-server/common"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
)

func TestSetResetFlags(t *testing.T) {
	tmsp := "1566975943000"
	cases := []struct {
		earliest  bool
		latest    bool
		timestamp string
		wantErr   error
		wantReset *jobapi.ForceReset
	}{
		{false, false, "", nil, nil},
		{true, false, "", nil, &jobapi.ForceReset{Type: common.JobOffsetTypeFromEarliest, Value: ""}},
		{false, true, "", nil, &jobapi.ForceReset{Type: common.JobOffsetTypeFromLatest, Value: ""}},
		{false, false, tmsp, nil, &jobapi.ForceReset{Type: common.JobOffsetTypeFromTimestamp, Value: tmsp}},
		{true, true, "", errMsgTooManyForceResets, nil},
		{true, false, tmsp, errMsgTooManyForceResets, nil},
		{false, true, tmsp, errMsgTooManyForceResets, nil},
	}

	req := new(jobapi.StartJobRequest)
	for i, c := range cases {
		forceResetEarliest, forceResetLatest, forceResetTimestamp = c.earliest, c.latest, c.timestamp
		got := setResetFlages(req)
		if !reflect.DeepEqual(got, c.wantErr) {
			t.Errorf("got: %v != want: %v, in case[%v]: %v\n", got, c.wantErr, i, c)
		}
		if nil == got && !reflect.DeepEqual(req.ForceReset, c.wantReset) {
			t.Errorf("ForceReset not match got: %v != want: %v, in case[%v]: %v\n", req.ForceReset, c.wantReset, i, c)
		}
	}
}
