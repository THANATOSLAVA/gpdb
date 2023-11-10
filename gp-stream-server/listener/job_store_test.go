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

func TestJobStore(t *testing.T) {
	// mocks
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	var err error
	mockjs := mock.NewMockJobStoreService(ctrl)
	var errAdd = errors.New("errAdd")
	var errRemove = errors.New("errRemove")
	var errSetStatus = errors.New("errSetStatus")
	mockjs.EXPECT().Add(gomock.Any(), gomock.Any()).Return(errAdd).AnyTimes()
	mockjs.EXPECT().Remove(gomock.Any(), gomock.Any()).Return(nil, errRemove)
	mockjs.EXPECT().SetStatus(gomock.Any(), gomock.Any()).Return(errSetStatus).Times(3)
	store, err := listener.NewJobStoreListener(mockjs)
	assert.NoError(t, err)

	cases := []struct {
		to      gpss.JobStatus
		wantErr error
	}{
		{gpss.JobStatusUnspecified, nil},
		{gpss.JobStatusSubmitted, errAdd},
		{gpss.JobStatusRemoved, errRemove},
		{gpss.JobStatusRunning, errSetStatus},
		{gpss.JobStatusStopped, errSetStatus},
		{gpss.JobStatusError, errSetStatus},
	}
	for _, c := range cases {
		e := event.StatusEvent{To: c.to}
		got := store.HandleWithError(e)
		assert.Equal(t, c.wantErr, got)
	}
}
