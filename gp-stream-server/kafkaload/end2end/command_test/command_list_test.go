package end2end

import (
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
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
		config := ParseConfig(configFile)
		topic1 := config.Kafka.Input.Source.Topic
		ctrl1 := Loader.KafkaLoader(configFile)
		jobID1 := ctrl1.JobID()

		configFile = GetConfigPath("end2end_test_command_list.yml")
		config = ParseConfig(configFile)
		topic2 := config.Kafka.Input.Source.Topic
		ctrl2 := Loader.KafkaLoader(configFile)
		jobID2 := ctrl2.JobID()

		output, _ := KafkaCommandArgs([]string{"list"})
		line := getLineByID(output, jobID1)
		Expect(strings.Contains(line, topic1)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())
		line = getLineByID(output, jobID2)
		Expect(strings.Contains(line, topic2)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())

		ctrl1.Wait()
		ctrl2.Wait()
		output, _ = KafkaCommandArgs([]string{"list"})
		Expect(strings.Contains(output, jobID1)).ShouldNot(BeTrue())
		Expect(strings.Contains(output, jobID2)).ShouldNot(BeTrue())
	})

	It("gpsscli list all jobs", func() {
		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		topic1 := config.Kafka.Input.Source.Topic
		ctrl := Loader.KafkaLoader(configFile)
		defer ctrl.Wait()
		jobID1 := ctrl.JobID()

		configFile = GetConfigPath("end2end_test_command_list.yml")
		config = ParseConfig(configFile)
		topic2 := config.Kafka.Input.Source.Topic
		_, jobID2, err := KafkaSubmit(configFile)
		Expect(err).To(BeNil())

		output, _ := KafkaCommandArgs([]string{"list", "--all"})
		line := getLineByID(output, jobID1)
		Expect(strings.Contains(line, topic1)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())
		line = getLineByID(output, jobID2)
		Expect(strings.Contains(line, topic2)).To(BeTrue())
		Expect(strings.Contains(line, "Stopped")).To(BeTrue())
		KafkaStop(jobID1)

	})
})
