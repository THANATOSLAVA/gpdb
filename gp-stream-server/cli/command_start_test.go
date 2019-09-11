package main

import (
	"reflect"
	"testing"

	"github.com/pivotal/gp-stream-server/kafkaload"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

func TestSetResetFlags(t *testing.T) {
	tmsp := "1566975943000"
	cases := []struct {
		earliest  bool
		latest    bool
		timestamp string
		wantErr   error
		wantReset *api.ForceReset
	}{
		{false, false, "", nil, nil},
		{true, false, "", nil, &api.ForceReset{kafkaload.JobOffsetTypeFromEarliest, ""}},
		{false, true, "", nil, &api.ForceReset{kafkaload.JobOffsetTypeFromLatest, ""}},
		{false, false, tmsp, nil, &api.ForceReset{kafkaload.JobOffsetTypeFromTimestamp, tmsp}},
		{true, true, "", errMsgTooManyForceResets, nil},
		{true, false, tmsp, errMsgTooManyForceResets, nil},
		{false, true, tmsp, errMsgTooManyForceResets, nil},
	}

	req := new(api.StartJobRequest)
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
