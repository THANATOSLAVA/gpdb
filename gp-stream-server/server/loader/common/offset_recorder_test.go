package common_test

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/server/loader/common"
)

var _ = Describe("offset recorder test", func() {
	It("batch task quit with interval exceeded", func() {
		offsetRecorder := common.NewOffsetRecorder()
		offsetRecorder.Reset()
		begin, end := offsetRecorder.GetOffsets()
		Expect(len(begin)).To(Equal(0))
		Expect(len(end)).To(Equal(0))

		streamFlowData := &common.StreamFlowData{Stream: "s1", BeginOffset: 0, EndOffset: 10}
		offsetRecorder.AfterSentToDownstream(streamFlowData)
		begin, end = offsetRecorder.GetOffsets()
		Expect(len(begin)).To(Equal(1))
		Expect(len(end)).To(Equal(1))
		Expect(begin["s1"]).To(Equal(int64(0)))
		Expect(end["s1"]).To(Equal(int64(10)))

		streamFlowData = &common.StreamFlowData{Stream: "s1", BeginOffset: 11, EndOffset: 15}
		offsetRecorder.AfterSentToDownstream(streamFlowData)
		begin, end = offsetRecorder.GetOffsets()
		Expect(len(begin)).To(Equal(1))
		Expect(len(end)).To(Equal(1))
		Expect(begin["s1"]).To(Equal(int64(0)))
		Expect(end["s1"]).To(Equal(int64(15)))

		streamFlowData = &common.StreamFlowData{Stream: "s2", BeginOffset: 25, EndOffset: 25}
		offsetRecorder.AfterSentToDownstream(streamFlowData)
		begin, end = offsetRecorder.GetOffsets()
		Expect(len(begin)).To(Equal(2))
		Expect(len(end)).To(Equal(2))
		Expect(begin["s1"]).To(Equal(int64(0)))
		Expect(end["s1"]).To(Equal(int64(15)))
		Expect(begin["s2"]).To(Equal(int64(25)))
		Expect(end["s2"]).To(Equal(int64(25)))

		offsetRecorder.Reset()
		begin, end = offsetRecorder.GetOffsets()
		Expect(len(begin)).To(Equal(0))
		Expect(len(end)).To(Equal(0))
	})
})
