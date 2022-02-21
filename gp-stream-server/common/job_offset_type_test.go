package common

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

const jobName = "JobOffsetTypeTest"

var req = &api.StartJobRequest{
	JobIdentifier: &api.JobIdentifier{Unit: &api.JobIdentifier_JobName{JobName: jobName}},
	ExtraOption: &api.ExtraOption{
		Unit: &api.ExtraOption_Kafka{
			Kafka: &api.KafkaSourceExtraOption{
				QuitAtEof:  true,
				KafkaReset: &api.KafkaReset{Unit: &api.KafkaReset_Earliest{Earliest: true}},
			},
		},
		SkipExplain: true,
	},
}

var _ = Describe("test JobOffsetType", func() {
	It("extra option from job request", func() {
		offset, _ := GetOffsetFromStartRequest(req)
		Expect(offset).To(Equal(JobOffsetTypeFromEarliest))

		qeof := GetQeofFromStartRequest(req)
		Expect(qeof).To(BeTrue())

		skipExpl := GetSkipExplain(req)
		Expect(skipExpl).To(BeTrue())
	})
})
