package end2end

import (
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("gpsscli start/stop job tests", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(testdbConn.Connection())
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
	})

	It("gpkafka restart a job with --quit-at-eof flag", func() {
		configFile := getConfigPath("simple_correct_2s_interval.yml")
		config := ParseConfig(configFile)
		source := &config.Kafka.Input.Source
		truncateTopic(source.Brokers, source.Topic, []int32{0})
		writeToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)

		_, jobID, _ := kafkaSubmit(configFile)
		output, _ := kafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		statusChanged := waitStatus(jobID, "Running", 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = waitStatus(jobID, "Stopped", 10)
		Expect(statusChanged).To(BeTrue())
		result := make([]string, 0)
		testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(result[0]).To(Equal("1"))

		writeToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
		//restart this job
		output, _ = kafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		statusChanged = waitStatus(jobID, "Running", 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = waitStatus(jobID, "Stopped", 10)
		Expect(statusChanged).To(BeTrue())
		result = make([]string, 0)
		testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result[0]).To(Equal("1"))
		Expect(result[1]).To(Equal("2"))
	})

	It("gpkafka restart a job with different flag", func() {
		configFile := getConfigPath("simple_correct_2s_interval.yml")
		config := ParseConfig(configFile)
		source := &config.Kafka.Input.Source
		truncateTopic(source.Brokers, source.Topic, []int32{0})
		writeToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)

		_, jobID, _ := kafkaSubmit(configFile)
		output, _ := kafkaCommandArgs([]string{"start", jobID})
		gplog.Debug(string(output))
		statusChanged := waitStatus(jobID, "Running", 10)
		Expect(statusChanged).To(BeTrue())
		//stop job
		kafkaStop(jobID)
		statusChanged = waitStatus(jobID, "Stopped", 10)

		writeToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
		//restart this job with --quit-at-eof
		output, _ = kafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		statusChanged = waitStatus(jobID, "Running", 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = waitStatus(jobID, "Stopped", 10)
		Expect(statusChanged).To(BeTrue())
		result := make([]string, 0)
		testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result[0]).To(Equal("1"))
		Expect(result[1]).To(Equal("2"))
	})
})
