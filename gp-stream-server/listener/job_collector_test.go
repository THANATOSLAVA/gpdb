package listener_test

import (
	"github.com/pivotal/gp-stream-server/listener"
	"testing"

	gomock "github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
)

func TestCollectorListener(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	var err error
	mockjc := mock.NewMockJobCollectService(ctrl)
	collector, err := listener.NewJobCollectorListener(mockjc)
	assert.NoError(t, err)
	var errInc = errors.New("errInc")
	var errDec = errors.New("errDec")
	var errIncRunning = errors.New("errIncRunning")
	var errDecRunning = errors.New("errDecRunning")
	mockjc.EXPECT().Inc(gomock.Any(), collector.TotalReq).Return(errInc)
	mockjc.EXPECT().Dec(gomock.Any(), collector.TotalReq).Return(errDec)
	mockjc.EXPECT().Inc(gomock.Any(), collector.RunningReq).Return(errIncRunning)
	mockjc.EXPECT().Dec(gomock.Any(), collector.RunningReq).Return(errDecRunning).Times(2)

	cases := []struct {
		from    gpss.JobStatus
		to      gpss.JobStatus
		wantErr error
	}{
		{gpss.JobStatusUnspecified, gpss.JobStatusUnspecified, nil}, // should not handle this event
		{gpss.JobStatusUnspecified, gpss.JobStatusSubmitted, errInc},
		{gpss.JobStatusUnspecified, gpss.JobStatusRemoved, errDec},
		{gpss.JobStatusStopped, gpss.JobStatusRunning, errIncRunning},
		{gpss.JobStatusRunning, gpss.JobStatusStopped, errDecRunning},
		{gpss.JobStatusRunning, gpss.JobStatusError, errDecRunning},
	}

	for _, c := range cases {
		e := event.StatusEvent{From: c.from, To: c.to}
		got := collector.HandleWithError(e)
		assert.Equal(t, c.wantErr, got)
	}
}
