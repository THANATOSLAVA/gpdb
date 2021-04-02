package fileload

import (
	"testing"

	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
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
