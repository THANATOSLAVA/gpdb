package event

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestIsRetryOn(t *testing.T) {
	retryInfo := &RetryInfo{
		Exist:         true,
		Enable:        true,
		Times:         5,
		MaxRetries:    5,
		RetryInterval: time.Duration(10 * time.Second),
	}
	got := retryInfo.IsRetryOn()
	assert.Equal(t, true, got)
	retryInfo = &RetryInfo{
		Exist:         false,
		Enable:        false,
		Times:         5,
		MaxRetries:    5,
		RetryInterval: time.Duration(10 * time.Second),
	}
	got = retryInfo.IsRetryOn()
	assert.Equal(t, false, got)
}

func TestIsRetryLimitReached(t *testing.T) {
	retryInfo := &RetryInfo{
		Exist:         true,
		Enable:        true,
		Times:         0,
		MaxRetries:    5,
		RetryInterval: time.Duration(10 * time.Second),
	}
	got := retryInfo.IsRetryLimitReached()
	assert.Equal(t, false, got)
	retryInfo = &RetryInfo{
		Exist:         true,
		Enable:        true,
		Times:         5,
		MaxRetries:    5,
		RetryInterval: time.Duration(10 * time.Second),
	}
	got = retryInfo.IsRetryLimitReached()
	assert.Equal(t, true, got)
}

func TestGetRemainRetryTimes(t *testing.T) {
	retryInfo := &RetryInfo{
		Exist:         true,
		Enable:        true,
		Times:         0,
		MaxRetries:    5,
		RetryInterval: time.Duration(10 * time.Second),
	}
	got := retryInfo.GetRemainRetryTimes()
	assert.Equal(t, 5, got)
	retryInfo = &RetryInfo{
		Exist:         true,
		Enable:        true,
		Times:         5,
		MaxRetries:    5,
		RetryInterval: time.Duration(10 * time.Second),
	}
	got = retryInfo.GetRemainRetryTimes()
	assert.Equal(t, 0, got)
}

func TestSetAutoStopFlag(t *testing.T) {
	var timerInfo1 = TimerInfo{
		RunningDuration:         time.Duration(1 * time.Second),
		AutoStopRestartInterval: time.Duration(1 * time.Second),
		MaxRestartTimes:         5,
		QuitAtEOFAfter:          "12:00:00",
		Times:                   0,
		AutoStopFlag:            false,
	}
	assert.Equal(t, false, timerInfo1.AutoStopFlag)
	timerInfo1.SetAutoStopFlag(true)
	assert.Equal(t, true, timerInfo1.AutoStopFlag)
}
