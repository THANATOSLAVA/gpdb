package kafkaload

import (
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("offset_record test", func() {
	It("NewKafkaHistoryRecordV1 success", func() {
		line := "0\t2018-11-27T07:20:33.500567Z\t2018-11-27T07:20:33.501016Z\t200\t1000"
		record := NewKafkaHistoryRecordV1(line)
		Expect(record).NotTo(BeNil())
		Expect(record.PartitionID).To(Equal(int32(0)))
		Expect(record.BeginOffset).To(Equal(int64(200)))
		Expect(record.EndOffset).To(Equal(int64(1000)))
		start, _ := time.Parse(time.RFC3339, "2018-11-27T07:20:33.500567Z")
		Expect(record.StartTime).To(Equal(start))
		end, _ := time.Parse(time.RFC3339, "2018-11-27T07:20:33.501016Z")
		Expect(record.EndTime).To(Equal(end))
	})

	It("NewKafkaHistoryRecordV1 fail", func() {
		line := "0\t2018-11-27T07:20:33.500567Z\t2018-11-27T07:20:33.501016Z\t200"
		record := NewKafkaHistoryRecordV1(line)
		Expect(record).To(BeNil())

		line = "aaa\t2018-11-27T07:20:33.500567Z\t2018-11-27T07:20:33.501016Z\t200\t1000"
		record = NewKafkaHistoryRecordV1(line)
		Expect(record).To(BeNil())

		line = "0\t2018-11-27 07:20:33.500567\t2018-11-27T07:20:33.501016Z\t200\t1000"
		record = NewKafkaHistoryRecordV1(line)
		Expect(record).To(BeNil())

		line = "0\t2018-11-27T07:20:33.500567Z\t2018-11-27 07:20:33.501016\t200\t1000"
		record = NewKafkaHistoryRecordV1(line)
		Expect(record).To(BeNil())

		line = "0\t2018-11-27 07:20:33.500567\t2018-11-27 07:20:33.501016\taaa\t1000"
		record = NewKafkaHistoryRecordV1(line)
		Expect(record).To(BeNil())

		line = "0\t2018-11-27T07:20:33.500567Z\t2018-11-27T07:20:33.501016Z\t200\taaa"
		record = NewKafkaHistoryRecordV1(line)
		Expect(record).To(BeNil())
	})
})
