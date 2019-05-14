package gpsstest

import (
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("Gpfdist config test", func() {

	It("External table gpfdist address is invalid", func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn)
		StartGpssWithConfig("invalid_host.json")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		message := "test string1"

		configFile := GetConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		KafkaWriteMessages([]string{message}, config)

		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).ShouldNot(BeNil())
		result := make([]int, 0)
		TestdbConn.Select(&result, "select count(*)  from pg_exttable where urilocation[1] LIKE '%gpfdist://longhostname.example.com:5001%';")
		Expect(result[0]).To(Equal(1))
	})
})
