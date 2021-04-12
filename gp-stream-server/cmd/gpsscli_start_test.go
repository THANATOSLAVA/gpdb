package cmd

import (
	"reflect"
	"testing"

	"github.com/pivotal/gp-stream-server/utils/util"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

func TestNewKafkaReset(t *testing.T) {
	tmsp := "1566975943000"
	cases := []struct {
		earliest  bool
		latest    bool
		timestamp string
		wantErr   error
		wantReset *api.KafkaReset
	}{
		{false, false, "", nil, nil},
		{true, false, "", nil, &api.KafkaReset{Unit: &api.KafkaReset_Earliest{Earliest: true}}},
		{false, true, "", nil, &api.KafkaReset{Unit: &api.KafkaReset_Latest{Latest: true}}},
		{false, false, tmsp, nil, &api.KafkaReset{Unit: &api.KafkaReset_Timestamp{Timestamp: tmsp}}},
		{true, true, "", errMsgTooManyForceResets, nil},
		{true, false, tmsp, errMsgTooManyForceResets, nil},
		{false, true, tmsp, errMsgTooManyForceResets, nil},
	}

	for i, c := range cases {
		forceResetEarliest, forceResetLatest, forceResetTimestamp = c.earliest, c.latest, c.timestamp
		got, err := newKafkaReset()
		if !util.ErrMessageEqual(err, c.wantErr) {
			t.Errorf("got: %v != want: %v, in case[%v]: %v\n", got, c.wantErr, i, c)
		}
		if nil == got && !reflect.DeepEqual(got, c.wantReset) {
			t.Errorf("ForceReset not match got: %v != want: %v, in case[%v]: %v\n", got, c.wantReset, i, c)
		}
	}
}
