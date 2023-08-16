package cluster

import (
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pkg/errors"
)

type JobEvent int

const (
	JobEventUserSubmit JobEvent = iota
	JobEventUserStart
	JobEventUserStop
	JobEventUserRemove
	JobEventSchedule
	JobEventPend
	JobEventRunSuccess
	JobEventRunError
)

func (e JobEvent) String() string {
	switch e {
	case JobEventUserSubmit:
		return "submit"
	case JobEventUserStart:
		return "start"
	case JobEventUserStop:
		return "stop"
	case JobEventUserRemove:
		return "remove"
	case JobEventSchedule:
		return "schedule"
	case JobEventPend:
		return "pend"
	case JobEventRunError:
		return "run error"
	case JobEventRunSuccess:
		return "run success"
	}
	return "unknown job event"
}

func Transfer(current gpss.JobStatus, event JobEvent) (gpss.JobStatus, error) {
	switch current {
	case gpss.JobStatusPending:
		switch event {
		case JobEventSchedule:
			return gpss.JobStatusRunning, nil
		case JobEventUserStop:
			return gpss.JobStatusStopped, nil
		}
	case gpss.JobStatusRunning:
		switch event {
		case JobEventRunSuccess:
			return gpss.JobStatusSuccess, nil
		case JobEventRunError:
			return gpss.JobStatusError, nil
		case JobEventUserStop:
			return gpss.JobStatusStopped, nil
		case JobEventPend:
			return gpss.JobStatusPending, nil
		}
	case gpss.JobStatusSubmitted, gpss.JobStatusSuccess, gpss.JobStatusError, gpss.JobStatusStopped:
		switch event {
		case JobEventUserSubmit:
			return gpss.JobStatusSubmitted, nil
		case JobEventUserStart:
			return gpss.JobStatusPending, nil
		case JobEventUserStop:
			return gpss.JobStatusStopped, nil
		case JobEventUserRemove:
			return gpss.JobStatusRemoved, nil
		}
	}
	return current, errors.Errorf("current job status:%s, can't %s", current, event)
}
