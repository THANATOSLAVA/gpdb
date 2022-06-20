package event

import (
	"time"
)

// RetryInfo contains all info about job retry.
type RetryInfo struct {
	Exist         bool          // has retry or not
	Enable        bool          // need to turn retry off if needed
	Times         int           // times that has been already tried, clear if job begins to run
	MaxRetries    int           // same as JobInfo.MaxRetries, for easily used
	RetryInterval time.Duration // same as JobInfo.RetryInterval, for easily used
}

// IsRetryOn return True if job retry is enabled
func (retryInfo RetryInfo) IsRetryOn() bool {
	if !retryInfo.Exist {
		return false
	}
	return retryInfo.Enable
}

// IsRetryLimitReached return False if retry times limit reached?
func (retryInfo RetryInfo) IsRetryLimitReached() bool {
	limit := retryInfo.MaxRetries
	if limit < 0 {
		return false
	}
	times := retryInfo.Times
	return times >= limit
}

// GetRemainRetryTimes return job's remaining retry times, -1 means forever
func (retryInfo RetryInfo) GetRemainRetryTimes() int {
	limit := retryInfo.MaxRetries
	if limit < 0 {
		return -1
	}
	return limit - retryInfo.getTimes()
}

func (retryInfo RetryInfo) getTimes() int {
	return retryInfo.Times
}
