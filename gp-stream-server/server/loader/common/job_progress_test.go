package common

import (
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/stretchr/testify/assert"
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
		pm := NewProgressMessage(0, "20220524 17:20:22.55", "20220528 18:10:22.6754", 2, 10, 2)
		pm.compute()
		Expect(pm.totalRows).To(Equal(pm.insertedRows + pm.rejectedRows))
	})
})

func TestInitProgressLogger(t *testing.T) {
	job := &ForeignSourceGreenplumTargetJob{
		info:         &gpss.JobInfo{Name: "job0"},
		serverConfig: common.NewDefaultConfig(),
	}
	err := job.initProgressLogger()
	assert.NoError(t, err)
	first := job.progressLogger
	assert.NotNil(t, first)
	// init multiple times, got the same object
	err = job.initProgressLogger()
	assert.NoError(t, err)
	assert.NotNil(t, job.progressLogger)
	err = job.initProgressLogger()
	assert.NoError(t, err)
	assert.NotNil(t, job.progressLogger)
}

func TestComposeProgressName(t *testing.T) {
	cases := []struct {
		name string
		id   string
		want string
	}{
		{"", "", ProgressLogPrefix + "_" + UnknownName + "_" + UnknownID},
		{"", "id", ProgressLogPrefix + "_" + UnknownName + "_id"},
		{"name", "", ProgressLogPrefix + "_name_" + UnknownID},
		{"xmen", "001", ProgressLogPrefix + "_xmen_001"},
		{"supermen", "002", ProgressLogPrefix + "_supermen_002"},
		{"batmen", "003", ProgressLogPrefix + "_batmen_003"},
		{"longjobnamecharacters", "123456789", ProgressLogPrefix + "_longjobnamecharacters_12345678"},
		{"中文字符", "中文ID", ProgressLogPrefix + "_中文字符_中文ID"},
		{"中文字符长度大于8", "中文ID长度大于8", ProgressLogPrefix + "_中文字符长度大于8_中文ID长度大于"},
	}
	for i, c := range cases {
		got := ComposeProgressName(c.name, c.id)
		if got != c.want {
			t.Errorf("case %v got: %v != want: %v\n", i, got, c.want)
		}
	}
}
