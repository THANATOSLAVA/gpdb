package load

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("kafka loader update tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_3_columns;")
			DropHistoryTables(TestdbConn)
		})

		It("load one row from kafka into database, match one column, update one column", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2);")
			message := "1,aa,3"

			configFile := GetConfigPath("simple_correct_update.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1;")
			Expect(result[0]).To(Equal(3))
		})
		It("load one row from kafka into database, empty target table", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			message := "1,aa,3"

			configFile := GetConfigPath("simple_correct_update.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).NotTo(BeNil())
		})
		It("load one row from kafka into database, match one column, update one column with condition", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2),(2, 'aa', 2);")

			message := "1,bb,2"

			configFile := GetConfigPath("simple_correct_update_condition.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT b from tbl_3_columns where a = 1 and c = 2;")
			Expect(result[0]).To(Equal("bb"))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT b from tbl_3_columns where a = 2 and c = 2;")
			Expect(result[0]).To(Equal("aa"))
		})
		It("load one row json data from kafka into database, match one column, update one column", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2);")
			message := `{"x": 1, "y": "aa", "z": 3}`

			configFile := GetConfigPath("simple_correct_update_json.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1;")
			Expect(result[0]).To(Equal(3))
		})
		It("match one column, update one column using gpload mapping style", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2);")
			message := `{"x": 1, "y": "aa", "z": 3}`
			configFile := GetConfigPath("simple_correct_mapping_convert.yml")
			jobconfig, err := jobconfig.ParseConfig(configFile)
			Expect(err).NotTo(HaveOccurred())
			config := jobconfig.ForeignSourceKafka
			KafkaWriteMessages([]string{message}, config)
			_, err = Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1;")
			Expect(result[0]).To(Equal(3))
		})
	})
})
