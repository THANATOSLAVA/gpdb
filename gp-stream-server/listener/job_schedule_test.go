package listener

import (
	"testing"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/stretchr/testify/assert"
)

var retryInfo1 = event.RetryInfo{
	Exist:         true,
	Enable:        true,
	Times:         0,
	MaxRetries:    5,
	RetryInterval: time.Duration(10 * time.Second),
}

var timerInfo1 = event.TimerInfo{
	RunningDuration:         time.Duration(1 * time.Second),
	AutoStopRestartInterval: time.Duration(1 * time.Second),
	MaxRestartTimes:         5,
	QuitAtEOFAfter:          "12:00:00",
	Times:                   0,
}

var retryInfo2 = event.RetryInfo{
	Exist:         true,
	Enable:        true,
	Times:         5,
	MaxRetries:    5,
	RetryInterval: time.Duration(10 * time.Second),
}

var timerInfo2 = event.TimerInfo{
	RunningDuration:         time.Duration(1 * time.Second),
	AutoStopRestartInterval: time.Duration(1 * time.Second),
	MaxRestartTimes:         5,
	QuitAtEOFAfter:          "12:00:00",
	Times:                   5,
}

func TestRetryCheck(t *testing.T) {
	got := retryCheck("job_retry_01", &retryInfo1)
	assert.Equal(t, true, got)
	got = retryCheck("job_retry_02", &retryInfo2)
	assert.Equal(t, false, got)
}

func TestRestartCheck(t *testing.T) {
	got := restartCheck("job_restart_01", &timerInfo1)
	assert.Equal(t, true, got)
	got = restartCheck("job_restart_02", &timerInfo2)
	assert.Equal(t, false, got)
}

func init() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameListener, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
