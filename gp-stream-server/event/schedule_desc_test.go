package event

import (
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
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
