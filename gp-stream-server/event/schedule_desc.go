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

// TimerInfo contains all info about job life.
type TimerInfo struct {
	RunningDuration         time.Duration // same as JobInfo.RunningDuration, for easily used
	AutoStopRestartInterval time.Duration // same as JobInfo.AutoStopRestartInterval, for easily used
	MaxRestartTimes         int           // same as JobInfo.MaxRestartTimes, for easily used
	QuitAtEOFAfter          string        // same as JobInfo.QuitAtEOFAfter, for easily used
	Times                   int           // times that has been already restarted, clear if job begins to run
	AutoStopFlag            bool          // if job is stopped by schedule, AutoStopFlag will be set as true
}

// Alert contains all info about job life.
type Alert struct {
	Command string        // same as JobInfo.Command, for easily used
	Workdir string        // same as JobInfo.Workdir, for easily used
	Timeout time.Duration // same as JobInfo.Timeout, for easily used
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

// IsRestartLimitReached return False if restart times limit reached?
func (timerInfo TimerInfo) IsRestartLimitReached() bool {
	limit := timerInfo.MaxRestartTimes
	if limit < 0 {
		return false
	}
	times := timerInfo.Times
	return times >= limit
}

// SetAutoStopFlag is applied to set AutoStopFlag,
// if you want the job stop by schedule, please set it as True before the job is sent to ScheduleChannel
func (timerInfo *TimerInfo) SetAutoStopFlag(flag bool) {
	timerInfo.AutoStopFlag = flag
}
