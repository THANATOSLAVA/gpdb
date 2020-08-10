package end2end

import (
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func getLineByID(output string, jobID string) string {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, jobID) {
			return line
		}
	}
	return ""
}

var _ = Describe("gpsscli list jobs tests", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text_2;")
		DropHistoryTables(TestdbConn)
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text_2(c1 TEXT);")
	})

	It("gpsscli list all running jobs", func() {
		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		source1 := config.Source
		TruncateTopic(source1.Brokers, source1.Topic, []int32{0})
		ctrl1 := Loader.KafkaLoader(configFile)
		jobID1 := ctrl1.JobID()

		configFile = GetConfigPath("end2end_test_command_list.yml")
		config = ParseConfigForTest(configFile)
		source2 := config.Source
		TruncateTopic(source2.Brokers, source2.Topic, []int32{0, 1})
		ctrl2 := Loader.KafkaLoader(configFile)
		jobID2 := ctrl2.JobID()

		output, _ := KafkaCommandArgs([]string{"list"})
		line := getLineByID(output, jobID1)
		Expect(line).To(ContainSubstring(source1.Topic))
		Expect(line).To(ContainSubstring(job.JobRunningMsg))
		line = getLineByID(output, jobID2)
		Expect(line).To(ContainSubstring(source2.Topic))
		Expect(line).To(ContainSubstring(job.JobRunningMsg))

		_, err := ctrl1.Wait()
		Expect(err).To(Succeed())
		_, err = ctrl2.Wait()
		Expect(err).To(Succeed())
		output, _ = KafkaCommandArgs([]string{"list"})
		Expect(output).ToNot(ContainSubstring(jobID1))
		Expect(output).ToNot(ContainSubstring(jobID2))
	})

	It("gpsscli list all jobs", func() {
		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		source1 := config.Source
		TruncateTopic(source1.Brokers, source1.Topic, []int32{0})
		ctrl := Loader.KafkaLoader(configFile)
		defer func() {
			_, err := ctrl.Wait()
			Expect(err).To(Succeed())
		}()
		jobID1 := ctrl.JobID()

		configFile = GetConfigPath("end2end_test_command_list.yml")
		config = ParseConfigForTest(configFile)
		source2 := config.Source
		TruncateTopic(source2.Brokers, source2.Topic, []int32{0, 1})
		_, jobID2, err := KafkaSubmit(configFile)
		Expect(err).To(BeNil())

		output, _ := KafkaCommandArgs([]string{"list", "--all"})
		line := getLineByID(output, jobID1)
		Expect(line).To(ContainSubstring(source1.Topic))
		Expect(line).To(ContainSubstring(job.JobRunningMsg))
		line = getLineByID(output, jobID2)
		Expect(line).To(ContainSubstring(source2.Topic))
		Expect(line).To(ContainSubstring(job.JobStoppedMsg))
		_, err = KafkaStop(jobID1)
		Expect(err).To(Succeed())
	})
})
