package end2end

import (
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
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
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn.Connection())
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
	})

	It("gpsscli list all running jobs", func() {
		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		topic1 := config.Kafka.Input.Source.Topic
		_, jobID1, err := Loader.KafkaLoader(configFile)
		Expect(err).To(BeNil())

		configFile = GetConfigPath("simple_correct_2_parts.yml")
		config = ParseConfig(configFile)
		topic2 := config.Kafka.Input.Source.Topic
		_, jobID2, err := Loader.KafkaLoader(configFile)
		Expect(err).To(BeNil())

		output, _ := KafkaCommandArgs([]string{"list"})
		line := getLineByID(output, jobID1)
		Expect(strings.Contains(line, topic1)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())
		line = getLineByID(output, jobID2)
		Expect(strings.Contains(line, topic2)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())

		KafkaStop(jobID1)
		KafkaStop(jobID2)
		output, _ = KafkaCommandArgs([]string{"list"})
		Expect(strings.Contains(output, jobID1)).ShouldNot(BeTrue())
		Expect(strings.Contains(output, jobID2)).ShouldNot(BeTrue())
	})

	It("gpsscli list all jobs", func() {
		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		topic1 := config.Kafka.Input.Source.Topic
		_, jobID1, err := Loader.KafkaLoader(configFile)
		Expect(err).To(BeNil())

		configFile = GetConfigPath("simple_correct_2_parts.yml")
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
