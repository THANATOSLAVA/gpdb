package end2end

import (
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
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
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(testdbConn.Connection())
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
	})

	It("gpsscli list all running jobs", func() {
		configFile := getConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		topic1 := config.Kafka.Input.Source.Topic
		_, jobID1, err := kafkaLoader(configFile)
		Expect(err).To(BeNil())

		configFile = getConfigPath("simple_correct_2_parts.yml")
		config = ParseConfig(configFile)
		topic2 := config.Kafka.Input.Source.Topic
		_, jobID2, err := kafkaLoader(configFile)
		Expect(err).To(BeNil())

		output, _ := kafkaCommandArgs([]string{"list"})
		line := getLineByID(output, jobID1)
		Expect(strings.Contains(line, topic1)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())
		line = getLineByID(output, jobID2)
		Expect(strings.Contains(line, topic2)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())

		kafkaStop(jobID1)
		kafkaStop(jobID2)
		output, _ = kafkaCommandArgs([]string{"list"})
		Expect(strings.Contains(output, jobID1)).ShouldNot(BeTrue())
		Expect(strings.Contains(output, jobID2)).ShouldNot(BeTrue())
	})

	It("gpsscli list all jobs", func() {
		configFile := getConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		topic1 := config.Kafka.Input.Source.Topic
		_, jobID1, err := kafkaLoader(configFile)
		Expect(err).To(BeNil())

		configFile = getConfigPath("simple_correct_2_parts.yml")
		config = ParseConfig(configFile)
		topic2 := config.Kafka.Input.Source.Topic
		_, jobID2, err := kafkaSubmit(configFile)
		Expect(err).To(BeNil())

		output, _ := kafkaCommandArgs([]string{"list", "--all"})
		line := getLineByID(output, jobID1)
		Expect(strings.Contains(line, topic1)).To(BeTrue())
		Expect(strings.Contains(line, "Running")).To(BeTrue())
		line = getLineByID(output, jobID2)
		Expect(strings.Contains(line, topic2)).To(BeTrue())
		Expect(strings.Contains(line, "Stopped")).To(BeTrue())
		kafkaStop(jobID1)
	})
})
