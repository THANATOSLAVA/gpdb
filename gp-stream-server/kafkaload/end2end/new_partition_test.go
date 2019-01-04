package end2end

import (
	"fmt"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("end2end test for detecting new partition", func() {
	BeforeEach(func() {
		DropHistoryTables(TestdbConn.Connection())
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

	})
	It("gpkafka load can detect new partitions if job is restarted", func() {
		configFile := GetConfigPath("end2end_test_new_partition.yml")
		config := ParseConfig(configFile)

		source := &config.Kafka.Input.Source
		ctrl := NewKafkaTopicControl("localhost:2181")
		ctrl.Delete(source.Topic)
		time.Sleep(1)
		ctrl.Create(source.Topic, 1)
		time.Sleep(1)
		numMessages := 1000
		messages := make([]string, numMessages)
		for i := 0; i < numMessages; i++ {
			messages[i] = fmt.Sprintf("test message %d", i)
		}
		// Partition 0 has 1000 messages
		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0)
		_, jobid, err := KafkaSubmit(configFile)
		Expect(err).To(BeNil())
		KafkaStart(jobid)
		time.Sleep(time.Second)
		KafkaStop(jobid)
		result := make([]int, 0)
		err = TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(numMessages))
		ctrl.Alter(source.Topic, 2)
		// Partition 0 has 2000 messages
		// Partition 1 has 1000 messages
		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, 0)
		KafkaStartEOF(jobid)
		KafkaWait(jobid)

		result = make([]int, 0)
		err = TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(numMessages * 3))
		output, err := KafkaHistory(configFile, "all")
		Expect(err).To(BeNil())
		lines := strings.Split(output, "\n")
		offsets := make([]int64, 2)

		// Skip header line and empty line
		for _, line := range lines[1:] {
			if len(line) == 0 {
				continue
			}
			record, err := ParseHistoryRecord(line)
			Expect(err).To(BeNil())
			// Expect continuous history records
			Expect(offsets[record.PartitionID]).To(Equal(record.BeginOffset))
			offsets[record.PartitionID] = record.EndOffset
		}
		Expect(offsets[0]).To(Equal(int64(numMessages * 2)))
		Expect(offsets[1]).To(Equal(int64(numMessages)))
	})

	It("gpkafka load data from exist partitions if new partitions are added to topic", func() {
		configFile := GetConfigPath("end2end_test_new_partition.yml")
		config := ParseConfig(configFile)

		source := &config.Kafka.Input.Source
		ctrl := NewKafkaTopicControl("localhost:2181")
		ctrl.Delete(source.Topic)
		time.Sleep(1)
		ctrl.Create(source.Topic, 1)
		time.Sleep(1)
		numMessages := 1000
		messages := make([]string, numMessages)
		for i := 0; i < numMessages; i++ {
			messages[i] = fmt.Sprintf("test message %d", i)
		}
		// Partition 0 has 1000 messages
		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0)
		_, jobid, err := KafkaSubmit(configFile)
		Expect(err).To(BeNil())
		KafkaStart(jobid)

		ctrl.Alter(source.Topic, 2)
		// Partition 0 has 2000 messages
		// Partition 1 has 1000 messages
		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, 0)
		time.Sleep(time.Second)

		result := make([]int, 0)
		err = TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(err).To(BeNil())
		// Only partition 0 is loaded
		Expect(result[0]).To(Equal(numMessages * 2))

		KafkaStop(jobid)

		output, err := KafkaHistory(configFile, "all")
		Expect(err).To(BeNil())
		lines := strings.Split(output, "\n")

		// Skip header line and empty line
		for _, line := range lines[1:] {
			if len(line) == 0 {
				continue
			}
			record, err := ParseHistoryRecord(line)
			Expect(err).To(BeNil())
			// Expect continuous history records
			Expect(record.PartitionID).To(Equal(int32(0)))
		}
	})
})
