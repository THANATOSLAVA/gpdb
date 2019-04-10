package load

import (
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("kafka loader end to end test for kafka property", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn.Connection())
	})

	It("gpkafka fail to load data into database if kafka version is old", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		message := "test string1"
		errorMesage := "Required feature not supported by broker: Failed to get earlist offsets"
		configFile := GetConfigPath("end2end_test_kafka_property_version.yml")
		config := ParseConfig(configFile)
		KafkaWriteMessages([]string{message}, config)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).ShouldNot(BeNil())
		Expect(strings.Contains(output, errorMesage)).To(BeTrue())
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		Expect(result[0]).To(Equal(0))
	})
	It("gpkafka error if kafka property is invalid", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		message := "test string1"
		errorMesage := "No such configuration property"
		configFile := GetConfigPath("end2end_test_invalid_kafka_property.yml")
		config := ParseConfig(configFile)
		KafkaWriteMessages([]string{message}, config)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).ShouldNot(BeNil())
		Expect(strings.Contains(output, errorMesage)).To(BeTrue())
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		Expect(result[0]).To(Equal(0))
	})
})
