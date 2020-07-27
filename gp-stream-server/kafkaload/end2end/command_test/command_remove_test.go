package end2end

import (
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka end to end integration tests", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn)
	})

	It("job doesn't exist", func() {
		output, err := KafkaRemove("notexist")
		Expect(err).To(BeNil())
		Expect(strings.Contains(output, "Job can not be found")).To(BeTrue())
	})

	It("job exist, stop and remove", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		KafkaWriteMessages([]string{"test"}, config)
		ctrl := Loader.KafkaLoader(configFile)
		id := ctrl.JobID()
		_, err := ctrl.Wait()
		Expect(err).To(BeNil())

		output, err := KafkaRemove(id)
		Expect(err).To(BeNil())
		Expect(strings.Contains(output, "Job removed: "+id)).To(BeTrue())
	})

	It("job exist, remove multiple jobs", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		KafkaWriteMessages([]string{"test"}, config)
		ctrl1 := Loader.KafkaLoader(configFile)
		id1 := ctrl1.JobID()

		configFile2 := GetConfigPath("simple_correct_2_parts.yml")
		_, id2, err := KafkaSubmit(configFile2)
		Expect(err).To(BeNil())

		output, err := KafkaRemove("notexist", id1, id2)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Error removing notexist"))

		message := fmt.Sprintf("Job %s is still running", ctrl1.JobName())
		Expect(output).To(ContainSubstring(message))
		Expect(output).To(ContainSubstring("Job removed: " + id2))

		_, err = ctrl1.Wait()
		Expect(err).To(BeNil())
		output, err = KafkaRemove(id1)
		Expect(err).To(BeNil())
		Expect(output).To(ContainSubstring("Job removed: " + id1))
	})

})
