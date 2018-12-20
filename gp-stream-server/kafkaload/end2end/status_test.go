package end2end

import (
	"fmt"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("gpsscli status end to end tests", func() {
	Describe("gpsscli job runs successfully, check status", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})

		It("gpsscli job runs without quit-at-eof, check status ", func() {

			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := ParseConfig(configFile)

			TruncateTopic(config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, []int32{0, 1})
			message := "test string"
			//write to partition 0
			WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
			_, jobID, _ := kafkaLoader(configFile)
			time.Sleep(1 * time.Second)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
			output, err := kafkaGetStatus(jobID)
			Expect(err).Should(BeNil())
			Expect(strings.Contains(output, `status Running`)).To(BeTrue())
			kafkaStop(jobID)
			statusChanged := waitStatus(jobID, "status Stopped", 10)
			Expect(statusChanged).To(BeTrue())
		})
	})

	Describe("gpsscli job starts failed, status should be error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})
		It("init offset fail, gpsscli job status should be Error", func() {
			configFile := getConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			KafkaLoaderEndEOF(configFile)

			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"3"}, source.Brokers, source.Topic, 0, 0)

			_, jobID, _ := kafkaLoader(configFile)
			statusChanged := waitStatus(jobID, "status Error", 10)
			Expect(statusChanged).To(BeTrue())
		})
	})

	Describe("gpsscli start/stop test", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})
		It("gpsscli stops a stopped job, should be no errorr", func() {
			configFile := getConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)

			_, jobID, _ := kafkaLoader(configFile)
			waitStatus(jobID, "Running", 10)
			kafkaStop(jobID)
			statusChanged := waitStatus(jobID, "Stopped", 10)
			Expect(statusChanged).To(BeTrue())
			_, err := kafkaStop(jobID)
			Expect(err).Should(BeNil())
			statusChanged = waitStatus(jobID, "Stopped", 10)
			Expect(statusChanged).To(BeTrue())
		})

		It("gpsscli stops error job, the status should still be error", func() {
			message := "test string6"
			configFile := getConfigPath("end2end_test_invalid_table.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			_, jobID, _ := kafkaLoader(configFile)
			statusChanged := waitStatus(jobID, "Error", 10)
			Expect(statusChanged).To(BeTrue())
			kafkaStop(jobID)
			statusChanged = waitStatus(jobID, "Error", 10)
			Expect(statusChanged).To(BeTrue())
		})

		It("gpsscli starts an error job", func() {
			message := "test string6"
			configFile := getConfigPath("end2end_test_invalid_table.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			_, jobID, _ := kafkaLoader(configFile)
			statusChanged := waitStatus(jobID, "Error", 10)
			Expect(statusChanged).To(BeTrue())
			kafkaCommandArgs([]string{"start", jobID})
			statusChanged = waitStatus(jobID, "Error", 10)
			Expect(statusChanged).To(BeTrue())
		})

		It("gpsscli restarts a error job successfully, should clear error msg", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")

			configFile := getConfigPath("simple_correct.yml")
			_, jobID, _ := kafkaLoader(configFile)
			statusChanged := waitStatus(jobID, "Error", 10)
			Expect(statusChanged).To(BeTrue())
			output, err := kafkaGetStatus(jobID)
			Expect(err).Should(BeNil())
			Expect(strings.Contains(output, `"public.tbl_1_column_text" does not exist`)).To(BeTrue())

			//create target table, and restart the job
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			kafkaCommandArgs([]string{"start", jobID})
			output, err = kafkaGetStatus(jobID)
			Expect(err).Should(BeNil())
			Expect(strings.Contains(output, `status Running`)).To(BeTrue())
			Expect(strings.Contains(output, `errmsg []`)).To(BeTrue())
			Expect(strings.Contains(output, `"public.tbl_1_column_text" does not exist`)).NotTo(BeTrue())
			kafkaStop(jobID)
		})
	})
})
