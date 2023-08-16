package cluster

import (
	"errors"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
)

var _ = Describe("common test", func() {
	It("test job status machine", func() {
		cases := []struct {
			current gpss.JobStatus
			event   JobEvent
			next    gpss.JobStatus
			err     error
		}{
			{gpss.JobStatusSubmitted, JobEventUserSubmit, gpss.JobStatusSubmitted, nil},
			{gpss.JobStatusSubmitted, JobEventUserStart, gpss.JobStatusPending, nil},
			{gpss.JobStatusSubmitted, JobEventUserStop, gpss.JobStatusStopped, nil},
			{gpss.JobStatusSubmitted, JobEventUserRemove, gpss.JobStatusRemoved, nil},
			{gpss.JobStatusSubmitted, JobEventSchedule, gpss.JobStatusSubmitted, errors.New("current job status:JobStatusSubmitted, can't schedule")},
			{gpss.JobStatusSubmitted, JobEventPend, gpss.JobStatusSubmitted, errors.New("current job status:JobStatusSubmitted, can't pend")},
			{gpss.JobStatusSubmitted, JobEventRunSuccess, gpss.JobStatusSubmitted, errors.New("current job status:JobStatusSubmitted, can't run success")},
			{gpss.JobStatusSubmitted, JobEventRunError, gpss.JobStatusSubmitted, errors.New("current job status:JobStatusSubmitted, can't run error")},

			{gpss.JobStatusPending, JobEventUserSubmit, gpss.JobStatusPending, errors.New("current job status:JobStatusPending, can't submit")},
			{gpss.JobStatusPending, JobEventUserStart, gpss.JobStatusPending, errors.New("current job status:JobStatusPending, can't start")},
			{gpss.JobStatusPending, JobEventUserStop, gpss.JobStatusStopped, nil},
			{gpss.JobStatusPending, JobEventUserRemove, gpss.JobStatusRemoved, errors.New("current job status:JobStatusPending, can't remove")},
			{gpss.JobStatusPending, JobEventSchedule, gpss.JobStatusRunning, nil},
			{gpss.JobStatusPending, JobEventPend, gpss.JobStatusPending, errors.New("current job status:JobStatusPending, can't pend")},
			{gpss.JobStatusPending, JobEventRunSuccess, gpss.JobStatusPending, errors.New("current job status:JobStatusPending, can't run success")},
			{gpss.JobStatusPending, JobEventRunError, gpss.JobStatusPending, errors.New("current job status:JobStatusPending, can't run error")},

			{gpss.JobStatusRunning, JobEventUserSubmit, gpss.JobStatusSubmitted, errors.New("current job status:JobStatusRunning, can't submit")},
			{gpss.JobStatusRunning, JobEventUserStart, gpss.JobStatusPending, errors.New("current job status:JobStatusRunning, can't start")},
			{gpss.JobStatusRunning, JobEventUserStop, gpss.JobStatusStopped, nil},
			{gpss.JobStatusRunning, JobEventUserRemove, gpss.JobStatusRemoved, errors.New("current job status:JobStatusRunning, can't remove")},
			{gpss.JobStatusRunning, JobEventSchedule, gpss.JobStatusSubmitted, errors.New("current job status:JobStatusRunning, can't schedule")},
			{gpss.JobStatusRunning, JobEventPend, gpss.JobStatusPending, nil},
			{gpss.JobStatusRunning, JobEventRunSuccess, gpss.JobStatusSuccess, nil},
			{gpss.JobStatusRunning, JobEventRunError, gpss.JobStatusError, nil},

			{gpss.JobStatusSuccess, JobEventUserSubmit, gpss.JobStatusSubmitted, nil},
			{gpss.JobStatusSuccess, JobEventUserStart, gpss.JobStatusPending, nil},
			{gpss.JobStatusSuccess, JobEventUserStop, gpss.JobStatusStopped, nil},
			{gpss.JobStatusSuccess, JobEventUserRemove, gpss.JobStatusRemoved, nil},
			{gpss.JobStatusSuccess, JobEventSchedule, gpss.JobStatusSuccess, errors.New("current job status:JobStatusSuccess, can't schedule")},
			{gpss.JobStatusSuccess, JobEventPend, gpss.JobStatusSuccess, errors.New("current job status:JobStatusSuccess, can't pend")},
			{gpss.JobStatusSuccess, JobEventRunSuccess, gpss.JobStatusSuccess, errors.New("current job status:JobStatusSuccess, can't run success")},
			{gpss.JobStatusSuccess, JobEventRunError, gpss.JobStatusSuccess, errors.New("current job status:JobStatusSuccess, can't run error")},

			{gpss.JobStatusError, JobEventUserSubmit, gpss.JobStatusSubmitted, nil},
			{gpss.JobStatusError, JobEventUserStart, gpss.JobStatusPending, nil},
			{gpss.JobStatusError, JobEventUserStop, gpss.JobStatusStopped, nil},
			{gpss.JobStatusError, JobEventUserRemove, gpss.JobStatusRemoved, nil},
			{gpss.JobStatusError, JobEventSchedule, gpss.JobStatusSuccess, errors.New("current job status:JobStatusError, can't schedule")},
			{gpss.JobStatusError, JobEventPend, gpss.JobStatusSuccess, errors.New("current job status:JobStatusError, can't pend")},
			{gpss.JobStatusError, JobEventRunSuccess, gpss.JobStatusSuccess, errors.New("current job status:JobStatusError, can't run success")},
			{gpss.JobStatusError, JobEventRunError, gpss.JobStatusSuccess, errors.New("current job status:JobStatusError, can't run error")},

			{gpss.JobStatusStopped, JobEventUserSubmit, gpss.JobStatusSubmitted, nil},
			{gpss.JobStatusStopped, JobEventUserStart, gpss.JobStatusPending, nil},
			{gpss.JobStatusStopped, JobEventUserStop, gpss.JobStatusStopped, nil},
			{gpss.JobStatusStopped, JobEventUserRemove, gpss.JobStatusRemoved, nil},
			{gpss.JobStatusStopped, JobEventSchedule, gpss.JobStatusSuccess, errors.New("current job status:JobStatusStopped, can't schedule")},
			{gpss.JobStatusStopped, JobEventPend, gpss.JobStatusSuccess, errors.New("current job status:JobStatusStopped, can't pend")},
			{gpss.JobStatusStopped, JobEventRunSuccess, gpss.JobStatusSuccess, errors.New("current job status:JobStatusStopped, can't run success")},
			{gpss.JobStatusStopped, JobEventRunError, gpss.JobStatusSuccess, errors.New("current job status:JobStatusStopped, can't run error")},
		}
		for _, c := range cases {
			next, err := Transfer(c.current, c.event)
			if err == nil && c.err == nil {
				Expect(next).To(Equal(c.next))
				continue
			}
			Expect(c.err.Error()).To(Equal(err.Error()))
		}
	})
})
