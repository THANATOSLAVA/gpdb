package end2end

import (
	"fmt"
	"os/exec"
	"strings"

	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpsscli submit job tests", func() {
	Describe("gpsscli submit job tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})
		//cleanup work
		stopJob := func(jobName string) {
			//stop the job
			command := exec.Command(GetCliPath(), "stop", jobName)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Stop a job: %s", jobName)))
		}
		// the unnamed jobs with same unique job id will be assigned with the unique job id as the name
		It("gpsscli submit a correct job two times without name", func() {
			configFile := GetConfigPath("simple_correct.yml")

			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			jobID1 := GetJobIDFromLog(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobID1)))

			command = exec.Command(GetCliPath(), "submit", configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			jobID2 := GetJobIDFromLog(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobID2)))

			Expect(jobID1).To(Equal(jobID2))

			command = exec.Command(GetCliPath(), "start", jobID1)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s is started", jobID1)))

			command = exec.Command(GetCliPath(), "start", jobID2)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A job is running this config:%s.", jobID1)))

			//stop the job
			stopJob(jobID1)
		})

		It("gpsscli submit a correct job two times without name, and start the job after 1st submit, second submit not in force load mode", func() {
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			jobName := GetJobIDFromLog(string(output))
			//run a job
			command = exec.Command(GetCliPath(), "start", jobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s is started", jobName)))

			command = exec.Command(GetCliPath(), "submit", configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A same named job %s is already running", jobName)))

			//stop the job
			stopJob(jobName)
		})

		It("gpsscli submit a correct job two times without name, and start the job after 1st submit, second submit in force load mode", func() {
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			jobName := GetJobIDFromLog(string(output))
			//run a job
			command = exec.Command(GetCliPath(), "start", jobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s is started", jobName)))

			//force load will stop the job
			command = exec.Command(GetCliPath(), "submit", configFile, "--force-load")
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("found job %v, and its configuration is updated successfully", jobName)))
		})

		It("gpsscli submit a correct job two times with same name", func() {
			jobName := "test-with-name"
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring("JobID:"))
			command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("found job %s, and its configuration is updated successfully", jobName)))
		})

		It("gpsscli submit a wrong job config", func() {
			configFile := GetConfigPath("config_test_invalid_max_row.yml")
			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), "Invalid config parameter 'Kafka.Commit.Max_row'")).To(BeTrue())
		})

		It("gpsscli submit a job with name and the job can run successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			//submit a job with name
			jobName := "test-job-with-name"
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))
			//run a job
			command = exec.Command(GetCliPath(), "start", jobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s is started", jobName)))
			//write message to kafka
			message := "test string1"
			KafkaWriteMessages([]string{message}, config)
			//stop the job
			stopJob(jobName)
		})

		It("gpsscli submit jobs with same name, the second submit will replace config in force load mode", func() {
			jobName := "test-topic-1"
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))

			configFile = GetConfigPath("simple_correct_2_parts.yml")
			command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile, "--force-load")
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))
			Expect(string(output)).To(ContainSubstring(
				fmt.Sprintf("found job %v, and its configuration is updated successfully", jobName),
			))
		})

		It("gpsscli submit job which is already running without forceload mode", func() {
			jobName := "test-topic-1"
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))

			_, err := KafkaCommandArgs([]string{"start", jobName})
			Expect(err).To(BeNil())
			defer KafkaStop(jobName)
			statusChanged := WaitStatus(jobName, job.JobRunningMsg, 10)
			Expect(statusChanged).To(BeTrue())

			configFile = GetConfigPath("simple_correct_2_parts.yml")
			command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A same named job %s is already running", jobName)))

			//stop the job
			stopJob(jobName)
		})

		It("gpsscli submit job which is already running with forceload mode", func() {
			jobName := "test-topic-1"
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))

			_, err := KafkaCommandArgs([]string{"start", jobName})
			Expect(err).To(BeNil())
			defer KafkaStop(jobName)
			statusChanged := WaitStatus(jobName, job.JobRunningMsg, 10)
			Expect(statusChanged).To(BeTrue())

			configFile = GetConfigPath("simple_correct_2_parts.yml")
			command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile, "--force-load")
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("found job %v, and its configuration is updated successfully", jobName)))
		})

		It("gpsscli submit job while one dup named job is submitted and one dup config job is running, not in forceload mode", func() {
			jobName1 := "dup-name-job"
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			command := exec.Command(GetCliPath(), "submit", "--name", jobName1, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName1)))

			jobName2 := "dup-conf-job"
			configFile = GetConfigPath("simple_correct.yml")
			command = exec.Command(GetCliPath(), "submit", "--name", jobName2, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName2)))

			_, err := KafkaCommandArgs([]string{"start", jobName2})
			Expect(err).To(BeNil())
			defer KafkaStop(jobName2)
			statusChanged := WaitStatus(jobName2, job.JobRunningMsg, 10)
			Expect(statusChanged).To(BeTrue())

			jobName3 := "dup-name-job"
			configFile = GetConfigPath("simple_correct.yml")
			command = exec.Command(GetCliPath(), "submit", "--name", jobName3, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A job named %s with same config is already running", jobName2)))

			//stop job
			stopJob(jobName2)
		})

		It("gpsscli submit job while one dup named job is submitted and one dup config job is running, in forceload mode", func() {
			jobName1 := "dup-name-job"
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			command := exec.Command(GetCliPath(), "submit", "--name", jobName1, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName1)))

			jobName2 := "dup-conf-job"
			configFile = GetConfigPath("simple_correct.yml")
			command = exec.Command(GetCliPath(), "submit", "--name", jobName2, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName2)))

			_, err := KafkaCommandArgs([]string{"start", jobName2})
			Expect(err).To(BeNil())
			defer KafkaStop(jobName2)
			statusChanged := WaitStatus(jobName2, job.JobRunningMsg, 10)
			Expect(statusChanged).To(BeTrue())

			jobName3 := "dup-name-job"
			configFile = GetConfigPath("simple_correct.yml")
			command = exec.Command(GetCliPath(), "submit", "--name", jobName3, configFile, "--force-load")
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("found job %v, and its configuration is updated successfully", jobName1)))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("stopped job %v with same unique job ID", jobName2)))
		})

		//submit job with different name
		It("gpsscli submit jobs with different names", func() {
			jobName := "test-topic-1"
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))

			jobName = "test-topic-2"
			command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobID: %s", jobName)))
		})
	})
})
