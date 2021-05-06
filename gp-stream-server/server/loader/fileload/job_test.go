package fileload

import (
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
)

func TestNewJob(t *testing.T) {
	cases := []struct {
		name        string
		yaml        []byte
		maxRetries  int
		expectedErr error
		isConfigNil bool
	}{
		{"name0", nil, 0, nil, false},
		{"name1", []byte("yaml1"), 1, nil, false},
		{"name2", []byte("yaml2"), 2, nil, false},
		{"", []byte("yaml3"), 3, nil, false},    // name is empty
		{"name3", nil, 4, errEmptyConfig, true}, // err returned
	}

	for i, c := range cases {
		options := &JobOptions{
			Name: c.name,
			Yaml: c.yaml,
		}
		if !c.isConfigNil {
			options.Config = &fileconfig.Config{
				Schedule: shared.ConfigSchedule{
					MaxRetries: c.maxRetries,
				},
			}
		}

		got, err := NewJob(options)
		assert.Equal(t, c.expectedErr, err, i)
		if nil != err {
			assert.Nil(t, got, i)
			continue
		}
		if "" != c.name {
			assert.Equal(t, c.name, got.getName(), i)
		} else {
			assert.Equal(t, got.getID(), got.getName(), i)
		}
		assert.Equal(t, c.yaml, got.GetInfo().Yaml, i)
		assert.Equal(t, c.maxRetries, got.GetInfo().MaxRetries, i)
	}
}

func TestCreateExtension(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	job := &FileJob{}

	var gErr = errors.New("create extension gpss")
	var dErr = errors.New("create extension dataflow")
	cases := []struct {
		gpssErr     error
		dataflowErr error
		expectedErr error
	}{
		{nil, nil, nil},
		{gErr, nil, gErr},
		{nil, dErr, dErr},
	}

	for i, c := range cases {
		mockdb := mock.NewMockGPDBConnection(ctrl)
		mockdb.EXPECT().CreateExtension("gpss").Return(c.gpssErr)
		mockdb.EXPECT().CreateExtension("dataflow").Return(c.dataflowErr).AnyTimes()
		job.dbconn = mockdb
		got := job.createExtension()
		if got != c.expectedErr {
			t.Errorf("case: %v, got: %v != want: %v\n", i, got, c.expectedErr)
		}
	}
}
