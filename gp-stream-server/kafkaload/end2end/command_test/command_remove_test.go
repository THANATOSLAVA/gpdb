package end2end

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpkafka end to end integration tests", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn.Connection())
	})

	It("job doesn't exist", func() {
		output, err := KafkaRemove("notexist")
		Expect(err).To(BeNil())
		Expect(strings.Contains(output, "Job can not be found")).To(BeTrue())
	})

	It("job exist, stop and remove", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		KafkaWriteMessages([]string{"test"}, config)
		_, id, err := Loader.KafkaLoader(configFile)
		Expect(err).To(BeNil())
		_, err = KafkaStop(id)
		Expect(err).To(BeNil())

		output, err := KafkaRemove(id)
		Expect(err).To(BeNil())
		Expect(strings.Contains(output, "Job removed: "+id)).To(BeTrue())
	})

	It("job exist, remove multiple jobs", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		KafkaWriteMessages([]string{"test"}, config)
		_, id1, err := Loader.KafkaLoader(configFile)
		Expect(err).To(BeNil())

		_, id2, err := KafkaSubmit(configFile)
		Expect(err).To(BeNil())

		output, err := KafkaRemove("notexist", id1, id2)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Error removing notexist"))

		message := fmt.Sprintf("Job %s is still running", id1)
		Expect(output).To(ContainSubstring(message))
		Expect(output).To(ContainSubstring("Job removed: " + id2))

		output, err = KafkaStop(id1)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Stop a job: " + id1))
		output, err = KafkaRemove(id1)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Job removed: " + id1))
	})

})
