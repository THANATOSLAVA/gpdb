package load

import (
	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpss batch test", func() {
	Describe("gpkafkaload runs multiple batches", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})

		It("gpkafkaload can load multiple lines of data from kafka to GPDB", func() {
			numLines := 2500
			testString := "test string"

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s: %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
		})
	})

	Describe("gpkafkaload loads data in batches, a batch of data is committed to database in one single transaction", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_int_int;")
			DropHistoryTables(TestdbConn)
		})

		It("gpkafkaload commits a batch when the row size reaches 'max_row' in config", func() {
			numLines := 4000

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 int, c2 int);")

			configFile := GetConfigPath("end2end_test_max_row_1000_interval_0.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				// Use same value for the distribution key to make all data on the same segment.
				messages[i] = fmt.Sprintf("1, %d", i)
			}
			KafkaWriteMessages(messages, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_int_int where c1 = 1")
			Expect(result[0]).To(Equal(numLines))

			// xmin is a hidden column represent the transation id of the insert query.
			// Data of each batch has different transation id.
			// Since all data will be on the same segment, number of distinct transation id is equal to number batches.
			// In order to avoid bugs, the optimizer needs to be turned off.
			testhelper.AssertQueryRuns(TestdbConn, "set optimizer=off;")
			sql := `select count(distinct(xmin::text)) from tbl_int_int group by gp_segment_id;`
			batchSize := int(config.Commit.MaxRow)
			batchCount := (numLines-1)/batchSize + 1
			result = make([]int, 0)
			_ = TestdbConn.Select(&result, sql)
			Expect(result[0]).To(Equal(batchCount))
		})

		It("gpkafkaload commits a batch when the reading time reaches 'interval' in config", func() {
			numLines := 5000

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 int, c2 int);")

			configFile := GetConfigPath("end2end_test_max_row_0_interval_100ms.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				// Use same value for the distribution key to make all data on the same segment.
				messages[i] = fmt.Sprintf("1, %d", i)
			}
			KafkaWriteMessages(messages, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile, Verbose())
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_int_int where c1 = 1")
			Expect(result[0]).To(Equal(numLines))

			// xmin is a hidden column represent the transation id of the insert query.
			// Data of each batch has different transation id.
			// Since all data will be on the same segment, number of distinct transation id is equal to number batches.
			sql := `select count(distinct(xmin::text)) from tbl_int_int group by gp_segment_id;`
			result = make([]int, 0)
			_ = TestdbConn.Select(&result, sql)
			Expect(result[0] > 0).To(BeTrue())
		})
	})
})
