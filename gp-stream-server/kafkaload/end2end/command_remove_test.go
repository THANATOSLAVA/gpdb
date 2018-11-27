package end2end

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("gpkafka end to end integration tests", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(testdbConn.Connection())
	})

	It("job doesn't exist", func() {
		output, err := kafkaRemove("notexist")
		Expect(err).To(BeNil())
		Expect(strings.Contains(output, "Job can not be found")).To(BeTrue())
	})

	It("job exist, stop and remove", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		KafkaWriteMessages([]string{"test"}, config)
		_, id, err := kafkaLoader(configFile)
		Expect(err).To(BeNil())
		_, err = kafkaStop(id)
		Expect(err).To(BeNil())

		output, err := kafkaRemove(id)
		Expect(err).To(BeNil())
		Expect(strings.Contains(output, "Job removed: "+id)).To(BeTrue())
	})

	It("job exist, remove multiple jobs", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		KafkaWriteMessages([]string{"test"}, config)
		_, id1, err := kafkaLoader(configFile)
		Expect(err).To(BeNil())

		_, id2, err := kafkaSubmit(configFile)
		Expect(err).To(BeNil())

		output, err := kafkaRemove("notexist", id1, id2)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Error removing notexist"))

		message := fmt.Sprintf("Job %s is still running", id1)
		Expect(output).To(ContainSubstring(message))
		Expect(output).To(ContainSubstring("Job removed: " + id2))

		output, err = kafkaStop(id1)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Stop a job: " + id1))
		output, err = kafkaRemove(id1)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Job removed: " + id1))
	})
})
