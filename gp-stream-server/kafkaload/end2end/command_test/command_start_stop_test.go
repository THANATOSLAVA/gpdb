package end2end

import (
	"fmt"
	"github.com/pivotal/gp-stream-server/kafkaload"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpsscli start/stop job tests", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn)
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
	})

	It("gpsscli restart a job with --quit-at-eof flag", func() {
		configFile := GetConfigPath("simple_correct_2s_interval.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)

		_, jobID, _ := KafkaSubmit(configFile)
		output, _ := KafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		statusChanged := WaitStatus(jobID, kafkaload.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = WaitStatus(jobID, kafkaload.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())
		result := make([]string, 0)
		TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(result[0]).To(Equal("1"))

		WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
		//restart this job
		output, _ = KafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		statusChanged = WaitStatus(jobID, kafkaload.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = WaitStatus(jobID, kafkaload.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())
		result = make([]string, 0)
		TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result[0]).To(Equal("1"))
		Expect(result[1]).To(Equal("2"))
	})

	It("gpsscli restart a job with different flag", func() {
		configFile := GetConfigPath("simple_correct_2s_interval.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)

		_, jobID, _ := KafkaSubmit(configFile)
		output, _ := KafkaCommandArgs([]string{"start", jobID})
		gplog.Debug(string(output))
		statusChanged := WaitStatus(jobID, kafkaload.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		//stop job
		KafkaStop(jobID)
		statusChanged = WaitStatus(jobID, kafkaload.JobStoppedMsg, 10)

		WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
		//restart this job with --quit-at-eof
		output, _ = KafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		statusChanged = WaitStatus(jobID, kafkaload.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = WaitStatus(jobID, kafkaload.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())
		result := make([]string, 0)
		TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result[0]).To(Equal("1"))
		Expect(result[1]).To(Equal("2"))
	})

	It("gpsscli stop a job quit-at-eof", func() {

		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		message := "test string1"
		source := &config.Kafka.Input.Source
		baseoffset := GetPartitionOffset(source.Brokers, source.Topic, 0)
		KafkaWriteMessages([]string{message}, config)
		ctrl := Loader.KafkaLoader(configFile)
		jobID := ctrl.JobID()
		WaitForKafkaPartitionEOF(jobID, 0, baseoffset+1)

		ctrl.Wait()
		result := make([]int, 0)
		TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		Expect(result[0]).To(Equal(1))
		stopped := WaitStatus(jobID, kafkaload.JobStoppedMsg, 10)
		Expect(stopped).To(BeTrue())
	})
})
