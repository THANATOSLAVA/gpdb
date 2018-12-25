package end2end

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("gpsscli submit job tests", func() {
	Describe("gpsscli submit job tests", func() {

		It("gpsscli submit a correct job two times", func() {
			configFile := getConfigPath("simple_correct.yml")
			command := exec.Command(GpsscliPath, "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
			command = exec.Command(GpsscliPath, "submit", configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		})

		It("gpsscli submit a wrong job config", func() {
			configFile := getConfigPath("config_test_invalid_max_row.yml")
			command := exec.Command(GpsscliPath, "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), "Invalid config parameter 'Kafka.Commit.Max_row'")).To(BeTrue())
		})

		It("gpsscli submit a job with name and the job can run successfully", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			//submit a job with name
			jobName := "test-job-with-name"
			configFile := getConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			command := exec.Command(GpsscliPath, "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), fmt.Sprintf("JobID: %s", jobName))).To(BeTrue())
			//run a job
			command = exec.Command(GpsscliPath, "start", jobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), fmt.Sprintf("JobID: %s is started", jobName))).To(BeTrue())
			//write message to kafka
			message := "test string1"
			KafkaWriteMessages([]string{message}, config)
			//stop the job
			command = exec.Command(GpsscliPath, "stop", jobName)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), fmt.Sprintf("Stop a job: %s", jobName))).To(BeTrue())
		})

		It("gpsscli submit jobs with same name", func() {
			jobName := "test-topic-1"
			configFile := getConfigPath("simple_correct.yml")
			command := exec.Command(GpsscliPath, "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), fmt.Sprintf("JobID: %s", jobName))).To(BeTrue())

			command = exec.Command(GpsscliPath, "submit", "--name", jobName, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), fmt.Sprintf("A job named %s already exists", jobName))).To(BeTrue())
		})
		It("gpsscli submit jobs with different names", func() {
			jobName := "test-topic-2"
			configFile := getConfigPath("simple_correct.yml")
			command := exec.Command(GpsscliPath, "submit", "--name", jobName, configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), fmt.Sprintf("JobID: %s", jobName))).To(BeTrue())

			jobName = "test-topic-3"
			command = exec.Command(GpsscliPath, "submit", "--name", jobName, configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), fmt.Sprintf("JobID: %s", jobName))).To(BeTrue())
		})

	})
})
