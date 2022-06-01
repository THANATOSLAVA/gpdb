package kafkaload

import (
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
)

var _ = Describe("offset_record test", func() {
	It("NewKafkaHistoryRecordV1 success", func() {
		line := "0\t20181127 07:20:33.50057\t20181127 07:20:33.50102\t200\t1000"
		record := NewKafkaProgressRecord(line)
		Expect(record).NotTo(BeNil())
		Expect(record.PartitionID).To(Equal(int32(0)))
		Expect(record.BeginOffset).To(Equal(int64(200)))
		Expect(record.EndOffset).To(Equal(int64(1000)))
		start, _ := time.Parse(gpss.DateTimeStampFormat, "20181127 07:20:33.50057")
		Expect(record.StartTime).To(Equal(start))
		end, _ := time.Parse(gpss.DateTimeStampFormat, "20181127 07:20:33.50102")
		Expect(record.EndTime).To(Equal(end))
	})

	It("NewKafkaProgressRecord success", func() {
		line := "0\t20181127 07:20:33.50057\t20181127 07:20:33.50102\t200\t1000\t12345"
		record := NewKafkaProgressRecord(line)
		Expect(record).NotTo(BeNil())
		Expect(record.PartitionID).To(Equal(int32(0)))
		Expect(record.BeginOffset).To(Equal(int64(200)))
		Expect(record.EndOffset).To(Equal(int64(1000)))
		Expect(record.MsgSize).To(Equal(int64(12345)))
		start, _ := time.Parse(gpss.DateTimeStampFormat, "20181127 07:20:33.50057")
		Expect(record.StartTime).To(Equal(start))
		end, _ := time.Parse(gpss.DateTimeStampFormat, "20181127 07:20:33.50102")
		Expect(record.EndTime).To(Equal(end))
	})

	It("NewKafkaProgressRecordWithNoPartition success", func() {
		line := "20181127 07:20:33.50057\t20181127 07:20:33.50102\t1000\t15000\t1000\t0"
		record := NewProgressRecordWithoutPartition(line)
		Expect(record).NotTo(BeNil())
		Expect(record.MsgNum).To(Equal(int64(1000)))
		Expect(record.InsertedRecords).To(Equal(int64(1000)))
		Expect(record.RejectedRecords).To(Equal(int64(0)))
		Expect(record.MsgSize).To(Equal(int64(15000)))
		start, _ := time.Parse(gpss.DateTimeStampFormat, "20181127 07:20:33.50057")
		Expect(record.StartTime).To(Equal(start))
		end, _ := time.Parse(gpss.DateTimeStampFormat, "20181127 07:20:33.50102")
		Expect(record.EndTime).To(Equal(end))
	})

	It("NewKafkaHistoryRecordV1 fail", func() {
		line := "0\t20181127 07:20:33.50057\t20181127 07:20:33.50102\t200"
		record := NewKafkaProgressRecord(line)
		Expect(record).To(BeNil())

		line = "aaa\t20181127 07:20:33.50057\t20181127 07:20:33.50102\t200\t1000"
		record = NewKafkaProgressRecord(line)
		Expect(record).To(BeNil())

		line = "0\t2018-11-27 07:20:33.500567\t20181127 07:20:33.50102\t200\t1000"
		record = NewKafkaProgressRecord(line)
		Expect(record).To(BeNil())

		line = "0\t20181127 07:20:33.50057\t2018-11-27 07:20:33.501016\t200\t1000"
		record = NewKafkaProgressRecord(line)
		Expect(record).To(BeNil())

		line = "0\t2018-11-27 07:20:33.500567\t2018-11-27 07:20:33.501016\taaa\t1000"
		record = NewKafkaProgressRecord(line)
		Expect(record).To(BeNil())

		line = "0\t20181127 07:20:33.50057\t20181127 07:20:33.50102\t200\taaa"
		record = NewKafkaProgressRecord(line)
		Expect(record).To(BeNil())
	})
})

var _ = Describe("progress message test", func() {
	It("log info is right", func() {
		pm := newProgressMessage(0, "20220524 17:20:22.55", "20220528 18:10:22.6754", 2, 10, 2)
		pm.compute()
		Expect(pm.totalRows).To(Equal(pm.insertedRows + pm.rejectedRows))
	})
})
