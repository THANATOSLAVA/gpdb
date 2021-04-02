package manager

import (
	"testing"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/stretchr/testify/assert"
)

func TestNewJobDesc(t *testing.T) {
	cases := []struct {
		name       string
		id         string
		maxRetries int
		retryExist bool
		err        error
	}{
		{"", "id0", 0, false, errEmptyJobName},
		{"name0", "", 0, false, errEmptyJobID},
		{"name1", "id1", 0, false, nil},
		{"name1", "id1", 0, false, nil},
		{"name1", "id1", 1, true, nil},
		{"name1", "id1", -1, true, nil},
	}

	var info *gpss.JobInfo
	for i, c := range cases {
		if "" == c.name && "" == c.id {
			info = nil
		} else {
			info = &gpss.JobInfo{
				Name:       c.name,
				ID:         c.id,
				MaxRetries: c.maxRetries,
			}
		}
		pJob := &pesudoJob{
			info: info,
		}
		desc, err := newJobDesc(pJob, nil)
		assert.Equal(t, c.err, err, i)
		if nil != err {
			continue
		}
		assert.Equal(t, desc.getInfo(), *info)
		if "" == c.name {
			assert.Equal(t, c.id, desc.getName())
		}
		assert.Equal(t, c.retryExist, desc.retryInfo.exist)
		assert.Equal(t, c.retryExist, desc.retryInfo.enable)
	}
}
