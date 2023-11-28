package listener_test

import (
	"os"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/listener"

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
	AutoStopFlag:            false,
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
	AutoStopFlag:            false,
}

var infiniteTimerInfo = event.TimerInfo{
	RunningDuration:         time.Duration(1 * time.Second),
	AutoStopRestartInterval: time.Duration(1 * time.Second),
	MaxRestartTimes:         -1,
	QuitAtEOFAfter:          "12:00:00",
	Times:                   10000,
	AutoStopFlag:            false,
}

var alertInfo1 = &event.Alert{
	Command: "",
	Workdir: "",
	Timeout: time.Duration(10 * time.Second),
}

var eInfo1 = event.StatusEvent{
	JobAlert: alertInfo1,
}

var alertInfo2 = &event.Alert{
	Command: "/home/gpadmin/tmp123456789/test.sh",
	Workdir: "/home/gpadmin/tmp123456789", // we don't have this path
	Timeout: time.Duration(10 * time.Second),
}

var eInfo2 = event.StatusEvent{
	To:       gpss.JobStatusStopped,
	JobAlert: alertInfo2,
}

func TestAlert(t *testing.T) {
	// test case 1
	got := listener.Alert(eInfo1)
	assert.Equal(t, nil, got)
	// test case 2
	err := os.RemoveAll("/home/gpadmin/tmp123456789")
	assert.Equal(t, nil, err)
	got = listener.Alert(eInfo2)
	assert.NotNil(t, got)
}

func TestRetryCheck(t *testing.T) {
	got := listener.RetryCheck("job_retry_01", &retryInfo1)
	assert.Equal(t, true, got)
	got = listener.RetryCheck("job_retry_02", &retryInfo2)
	assert.Equal(t, false, got)
}

func TestRestartCheck(t *testing.T) {
	got := listener.RestartCheck("job_restart_01", &timerInfo1)
	assert.Equal(t, true, got)
	got = listener.RestartCheck("job_restart_02", &timerInfo2)
	assert.Equal(t, false, got)
	got = listener.RestartCheck("job_restart_03", &infiniteTimerInfo)
	assert.Equal(t, true, got)
}

func init() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameListener, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
