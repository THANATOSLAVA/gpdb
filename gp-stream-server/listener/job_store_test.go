package listener

import (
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
	mockjs.EXPECT().Add(jobStoreCtx, gomock.Any()).Return(errAdd).AnyTimes()
	mockjs.EXPECT().Remove(jobStoreCtx, gomock.Any()).Return(nil, errRemove)
	mockjs.EXPECT().SetStatus(jobStoreCtx, gomock.Any()).Return(errSetStatus).Times(3)
	mockjyp := mock.NewMockJobYamlProvider(ctrl)
	mockjyp.EXPECT().GetYaml(gomock.Any()).Return(nil, nil)

	store, err := NewJobStoreListener(mockjyp, mockjs)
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
		got := store.handle(e)
		assert.Equal(t, c.wantErr, got)
	}
}
