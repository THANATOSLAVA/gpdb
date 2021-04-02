package end2end

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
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
		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)

		_, jobID, _ := KafkaSubmit(configFile)
		output, _ := KafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), fmt.Sprintf("Job %s is started", jobID))).To(BeTrue())
		statusChanged := WaitStatus(jobID, testutil.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = WaitStatus(jobID, testutil.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())
		result := make([]string, 0)
		_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(result[0]).To(Equal("1"))

		WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
		//restart this job
		output, _ = KafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), fmt.Sprintf("Job %s is started", jobID))).To(BeTrue())
		statusChanged = WaitStatus(jobID, testutil.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = WaitStatus(jobID, testutil.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())
		result = make([]string, 0)
		_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result[0]).To(Equal("1"))
		Expect(result[1]).To(Equal("2"))
	})

	It("gpsscli restart a job with different flag", func() {
		configFile := GetConfigPath("simple_correct_2s_interval.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)

		_, jobID, _ := KafkaSubmit(configFile)
		output, _ := KafkaCommandArgs([]string{"start", jobID})
		gplog.Debug(string(output))
		statusChanged := WaitStatus(jobID, testutil.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		//stop job
		_, err := KafkaStop(jobID)
		Expect(err).To(Succeed())
		statusChanged = WaitStatus(jobID, testutil.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())

		WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
		//restart this job with --quit-at-eof
		output, _ = KafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), fmt.Sprintf("Job %s is started", jobID))).To(BeTrue())
		statusChanged = WaitStatus(jobID, testutil.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())
		statusChanged = WaitStatus(jobID, testutil.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())
		result := make([]string, 0)
		_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result[0]).To(Equal("1"))
		Expect(result[1]).To(Equal("2"))
	})

	It("gpsscli start and stop a job with jobName", func() {

		jobName := "job_with_name"

		configFile := GetConfigPath("simple_correct.yml")
		_, _, err := KafkaSubmit(configFile, "--name", jobName)
		Expect(err).To(BeNil())
		output, _ := KafkaCommandArgs([]string{"start", jobName, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), fmt.Sprintf("Job %s is started", jobName))).To(BeTrue())
		//stop by job name
		output, err = KafkaStop(jobName)
		Expect(err).To(BeNil())
		gplog.Debug(string(output))
		Expect(string(output)).To(ContainSubstring(cmd.StopJobSuccessMessage(jobName)))
	})

	It("gpsscli start and stop a job with jobID", func() {

		jobName := "job_with_name"

		configFile := GetConfigPath("simple_correct.yml")
		_, jobID, err := KafkaSubmit(configFile, "--name", jobName)
		Expect(err).To(BeNil())
		output, _ := KafkaCommandArgs([]string{"start", jobID, "--quit-at-eof"})
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), fmt.Sprintf("Job %s is started", jobID))).To(BeTrue())
		//stop by job name
		output, err = KafkaStop(jobID)
		Expect(err).To(BeNil())
		gplog.Debug(string(output))
		Expect(string(output)).To(ContainSubstring(cmd.StopJobSuccessMessage(jobID)))
	})
})
