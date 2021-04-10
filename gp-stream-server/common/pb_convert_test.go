package common

import (
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"

	"testing"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

func TestFillSubmitJobRequestJobOptionKafka(t *testing.T) {
	sch := shared.ConfigSchedule{
		RetryInterval: "5m",
		MaxRetries:    0,
	}
	commit := kafkaconfig.ConfigKafkaCommit{
		MaxRow:   1000,
		Interval: 1000,
	}
	cases := []struct {
		desc      string
		commit    kafkaconfig.ConfigKafkaCommit
		schedule  shared.ConfigSchedule
		jobOption *jobapi.JobOption
	}{
		{
			"default config",
			commit,
			sch,
			nil,
		},
		{
			"with consistency strong",
			kafkaconfig.ConfigKafkaCommit{
				Consistency: kafkaconfig.ConsistencyStrong,
			},
			sch,
			&jobapi.JobOption{
				Consistency: kafkaconfig.ConsistencyStrong,
			},
		},
	}

	for i, c := range cases {
		req := &jobapi.SubmitJobRequest{}
		kconfig := &kafkaconfig.Config{
			Commit:   c.commit,
			Schedule: c.schedule,
		}
		fillSubmitJobRequestJobOptionKafka(req, kconfig)
		if !compareJobOption(req.JobOption, c.jobOption) {
			t.Errorf("case %d: req.Option %+v != want c.jobOption: %+v\n", i, req.JobOption, c.jobOption)
		}
	}
}

func compareJobOption(opt1, opt2 *jobapi.JobOption) bool {
	if opt1 == nil || opt2 == nil {
		return true
	}
	if opt1 != nil && opt2 != nil {
		if !compareSchedule(opt1.Schedule, opt2.Schedule) ||
			opt1.Consistency != opt2.Consistency ||
			opt1.SaveFailingBatch != opt2.SaveFailingBatch ||
			opt1.RecoverFailingBatch != opt2.RecoverFailingBatch {
			return false
		}
		return true
	}
	return false
}

func compareSchedule(sch1, sch2 *jobapi.Schedule) bool {
	if sch1 == nil || sch2 == nil {
		return true
	}
	if sch1 != nil && sch2 != nil {
		if sch1.MaxRetries != sch2.MaxRetries ||
			sch1.RetryInterval != sch2.RetryInterval {
			return false
		}
		return true
	}
	return false
}
