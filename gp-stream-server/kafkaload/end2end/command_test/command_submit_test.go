package end2end

import (
	"fmt"
	"os/exec"
	"time"

	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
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
			Expect(string(output)).To(ContainSubstring(cmd.StopJobSuccessMessage(jobName)))
		}
		stopJobWithMessage := func(jobName string) string {
			//stop the job
			command := exec.Command(GetCliPath(), "stop", jobName)
			output, _ := command.CombinedOutput()
			return string(output)
		}

		removeJob := func(jobName string) {
			//remove the job
			command := exec.Command(GetCliPath(), "remove", jobName)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job removed: %s", jobName)))
		}

		It("gpsscli submit a wrong job config", func() {
			configFile := GetConfigPath("config_test_invalid_max_row.yml")
			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(kafkaconfig.ErrMaxCountOrIntervalInvalid.Error()))
		})

		It("gpsscli submit a job with name and the job can run successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			//submit a job with name
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			jobName := "simple_correct"
			TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

			command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName)))
			//run a job
			command = exec.Command(GetCliPath(), "start", jobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", jobName)))
			//write message to kafka
			message := "test string1"
			KafkaWriteMessages([]string{message}, config)
			//stop the job
			stopJob(jobName)
			//remove the job
			removeJob(jobName)
		})

		It("gpsscli submit a job without --name option", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := GetConfigPath("simple_correct.yml")
			expectedJobName := "simple_correct"

			config := ParseConfigForTest(configFile)
			TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", expectedJobName)))
			//run a job
			command = exec.Command(GetCliPath(), "start", expectedJobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", expectedJobName)))
			//write message to kafka
			message := "test string1"
			KafkaWriteMessages([]string{message}, config)
			//stop the job
			stopJob(expectedJobName)
			//remove the job
			removeJob(expectedJobName)
		})

		It("gpsscli submit a job and the v1 job config doesn't include ErrorLimit option", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := GetConfigPath("simple_correct_without_error_limit.yml")
			expectedJobName := "simple_correct_without_error_limit"

			config := ParseConfigForTest(configFile)
			TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", expectedJobName)))
			//run a job
			command = exec.Command(GetCliPath(), "start", expectedJobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", expectedJobName)))
			//write message to kafka
			message := "test string1"
			KafkaWriteMessages([]string{message}, config)
			//stop the job
			stopJob(expectedJobName)
			//remove the job
			removeJob(expectedJobName)
		})

		It("gpsscli submit a job and the v1 job config doesn't include ErrorLimit option and expected failed", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 int);")
			configFile := GetConfigPath("simple_correct_int_without_error_limit.yml")
			expectedJobName := "simple_correct_int_without_error_limit"

			config := ParseConfigForTest(configFile)
			TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", expectedJobName)))

			//run a job
			command = exec.Command(GetCliPath(), "start", expectedJobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", expectedJobName)))

			KafkaWriteMessages([]string{"1", "test string1"}, config)
			time.Sleep(2 * time.Second)

			//stop the job
			stopMsg := stopJobWithMessage(expectedJobName)
			Expect(stopMsg).To(ContainSubstring(`pq: invalid input syntax for integer: "test string1"`))
			//remove the job
			removeJob(expectedJobName)
		})

		It("gpsscli submit a job and the v2 job config doesn't include ErrorLimit option", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := GetConfigPath("simple_correct_v2_without_error_limit.yml")
			expectedJobName := "simple_correct_v2_without_error_limit"

			config := ParseConfigForTest(configFile)
			TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", expectedJobName)))
			//run a job
			command = exec.Command(GetCliPath(), "start", expectedJobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", expectedJobName)))
			//write message to kafka
			message := "test string1"
			KafkaWriteMessages([]string{message}, config)
			//stop the job
			stopJob(expectedJobName)
			//remove the job
			removeJob(expectedJobName)
		})

		It("gpsscli submit a job and the v2 job config doesn't include ErrorLimit option and expected failed", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 int);")
			configFile := GetConfigPath("simple_correct_v2_int_without_error_limit.yml")
			expectedJobName := "simple_correct_v2_int_without_error_limit"

			config := ParseConfigForTest(configFile)
			TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

			command := exec.Command(GetCliPath(), "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", expectedJobName)))

			//run a job
			command = exec.Command(GetCliPath(), "start", expectedJobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", expectedJobName)))

			KafkaWriteMessages([]string{"1", "test string1"}, config)
			time.Sleep(2 * time.Second)

			//stop the job
			stopMsg := stopJobWithMessage(expectedJobName)
			Expect(stopMsg).To(ContainSubstring(`pq: invalid input syntax for integer: "test string1"`))

			//remove the job
			removeJob(expectedJobName)
		})

		Context("Same name and same config. Submit without name, so their deafult job names are same", func() {
			// the unnamed jobs with same unique job id will be assigned with the unique job id as the name
			It("gpsscli submit a correct job two times without name", func() {
				configFile := GetConfigPath("simple_correct.yml")

				command := exec.Command(GetCliPath(), "submit", configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				jobID1 := GetJobNameFromLog(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobID1)))

				command = exec.Command(GetCliPath(), "submit", configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				jobID2 := GetJobNameFromLog(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobID2)))

				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("found job %v, and its configuration is updated successfully", jobID2)))
				Expect(jobID1).To(Equal(jobID2))
			})

			It("gpsscli submit a correct job two times without name, and start the job after 1st submit, second submit not in force load mode", func() {
				configFile := GetConfigPath("simple_correct.yml")
				config := ParseConfigForTest(configFile)
				TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

				command := exec.Command(GetCliPath(), "submit", configFile)
				output, _ := command.CombinedOutput()
				jobName := GetJobNameFromLog(string(output))
				//run a job
				command = exec.Command(GetCliPath(), "start", jobName)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", jobName)))

				command = exec.Command(GetCliPath(), "submit", configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A job named %s with same config is already running", jobName)))

				//stop the job
				stopJob(jobName)
			})

			It("gpsscli submit a correct job two times without name, and start the job after 1st submit, second submit in force load mode", func() {
				configFile := GetConfigPath("simple_correct.yml")
				config := ParseConfigForTest(configFile)
				TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

				command := exec.Command(GetCliPath(), "submit", configFile)
				output, _ := command.CombinedOutput()
				jobName := GetJobNameFromLog(string(output))
				//run a job
				command = exec.Command(GetCliPath(), "start", jobName)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("Job %s is started", jobName)))

				//force load will stop the job
				command = exec.Command(GetCliPath(), "submit", configFile, "--force")
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				//job is submitted
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName)))
			})
		})
		Context("With same job name and different config", func() {

			It("gpsscli submit a correct job two times with same name", func() {
				jobName := "test-with-name"
				configFile := GetConfigPath("simple_correct.yml")
				command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring("JobName:"))
				configFile = GetConfigPath("simple_correct_2_parts.yml")
				command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A same named job %s already exists", jobName)))
			})

			It("gpsscli submit jobs with same name and force, but different config, report error", func() {
				jobName := "test-topic-1"
				configFile := GetConfigPath("simple_correct.yml")
				command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName)))

				configFile = GetConfigPath("simple_correct_2_parts.yml")
				command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile, "--force")
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A same named job %s already exists", jobName)))
			})

			It("gpsscli submit job which is already running without force mode", func() {
				jobName := "test-topic-1"
				configFile := GetConfigPath("simple_correct.yml")
				config := ParseConfigForTest(configFile)
				TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

				command := exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName)))

				_, err := KafkaCommandArgs([]string{"start", jobName})
				Expect(err).To(BeNil())
				defer func() {
					_, err := KafkaStop(jobName)
					Expect(err).To(Succeed())
				}()
				statusChanged := WaitStatus(jobName, job.JobRunningMsg, 10)
				Expect(statusChanged).To(BeTrue())

				configFile = GetConfigPath("simple_correct_2_parts.yml")
				command = exec.Command(GetCliPath(), "submit", "--name", jobName, configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A same named job %s already exists", jobName)))

				//stop the job
				stopJob(jobName)
			})

		})

		Context("With dup config", func() {

			It("gpsscli submit job while one dup named job is submitted and one dup config job is running, not in force mode", func() {
				jobName1 := "dup-name-job"
				configFile := GetConfigPath("simple_correct_2_parts.yml")
				command := exec.Command(GetCliPath(), "submit", "--name", jobName1, configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName1)))

				jobName2 := "dup-conf-job"
				configFile = GetConfigPath("simple_correct.yml")
				config := ParseConfigForTest(configFile)
				TruncateTopic(config.Source.Brokers, config.Source.Topic, []int32{0})

				command = exec.Command(GetCliPath(), "submit", "--name", jobName2, configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName2)))

				_, err := KafkaCommandArgs([]string{"start", jobName2})
				Expect(err).To(BeNil())
				defer func() {
					_, err := KafkaStop(jobName2)
					Expect(err).To(Succeed())
				}()
				statusChanged := WaitStatus(jobName2, job.JobRunningMsg, 10)
				Expect(statusChanged).To(BeTrue())

				jobName3 := "dup-name-job"
				configFile = GetConfigPath("simple_correct.yml")
				command = exec.Command(GetCliPath(), "submit", "--name", jobName3, configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				//job1 and job3 have the same name , job2 and job2 have the same config
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A same named job %s already exists", jobName3)))

				//stop job
				stopJob(jobName2)
			})

			It("gpsscli submit jobs with different names, not force mode", func() {
				jobName1 := "test-topic-1"
				configFile := GetConfigPath("simple_correct.yml")
				command := exec.Command(GetCliPath(), "submit", "--name", jobName1, configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName1)))

				jobName2 := "test-topic-2"
				command = exec.Command(GetCliPath(), "submit", "--name", jobName2, configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName2)))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("found job %v, and its configuration is updated successfully", jobName1)))
			})

			It("gpsscli submit job with same config but different names, and on job is running, in force mode", func() {
				//name with blank space
				jobName1 := "job1 name"
				configFile := GetConfigPath("simple_correct.yml")
				command := exec.Command(GetCliPath(), "submit", "--name", jobName1, configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName1)))

				_, err := KafkaCommandArgs([]string{"start", jobName1})
				Expect(err).To(BeNil())
				statusChanged := WaitStatus(jobName1, job.JobRunningMsg, 10)
				Expect(statusChanged).To(BeTrue())

				jobName2 := "dump-name-job"
				configFile = GetConfigPath("simple_correct.yml")
				command = exec.Command(GetCliPath(), "submit", "--name", jobName2, configFile, "--force")
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName2)))

			})

			It("gpsscli submit job with same config but different names, and on job is running, not force mode", func() {
				jobName1 := "job1"
				configFile := GetConfigPath("simple_correct.yml")
				command := exec.Command(GetCliPath(), "submit", "--name", jobName1, configFile)
				output, _ := command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("JobName: %s", jobName1)))

				_, err := KafkaCommandArgs([]string{"start", jobName1})
				Expect(err).To(BeNil())
				defer func() {
					_, err := KafkaStop(jobName1)
					Expect(err).To(Succeed())
				}()
				statusChanged := WaitStatus(jobName1, job.JobRunningMsg, 10)
				Expect(statusChanged).To(BeTrue())

				jobName2 := "job2"
				configFile = GetConfigPath("simple_correct.yml")
				command = exec.Command(GetCliPath(), "submit", "--name", jobName2, configFile)
				output, _ = command.CombinedOutput()
				gplog.Debug(string(output))
				Expect(string(output)).To(ContainSubstring(fmt.Sprintf("A job named %s with same config is already running", jobName1)))
				Expect(string(output)).NotTo(ContainSubstring(fmt.Sprintf("JobName: %s", jobName2)))
			})
		})
	})
})
