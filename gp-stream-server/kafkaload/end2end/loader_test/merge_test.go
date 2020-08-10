package load

import (
	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("kafka loader merge tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_3_columns;")
			DropHistoryTables(TestdbConn)
		})

		It("merge one row from kafka into empty table, match one column, update one column", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			message := "1,aa,3"

			configFile := GetConfigPath("simple_correct_merge.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1;")
			Expect(result[0]).To(Equal(3))
		})
		It("merge multiple rows from kafka into table, match columns then update, otherwise insert", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2);")
			messages := []string{"1,aa,4", "1,bb,3"}

			configFile := GetConfigPath("simple_correct_merge.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages(messages, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			Expect(result[0]).To(Equal(4))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'bb';")
			Expect(result[0]).To(Equal(3))
		})
		It("merge multiple batches from kafka into table, match columns then update, otherwise insert", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2);")
			numLines := 2700
			messages := make([]string, numLines*2)
			for i := 0; i < numLines*2; i++ {
				if i%2 == 1 {
					messages[i] = fmt.Sprintf("%d,aa,%d", i, i)
				} else {
					messages[i] = fmt.Sprintf("%d,bb,%d", i, i)
				}
			}
			configFile := GetConfigPath("simple_correct_merge.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages(messages, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			Expect(result[0]).To(Equal(1))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_3_columns where b = 'aa';")
			Expect(result[0]).To(Equal(numLines))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_3_columns where b = 'bb';")
			Expect(result[0]).To(Equal(numLines))
		})
		It("merge json format multiple rows from kafka into table, match columns then update, otherwise insert", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2),(2, 'aa', 6);")
			messages := []string{`{"x": 1, "y": "aa", "z": 4}`, `{"x": 1, "y": "bb", "z": 3}`, `{"x": 2, "y": "aa", "z": 5}`}

			configFile := GetConfigPath("simple_correct_merge_json.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages(messages, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			//c is updated
			Expect(result[0]).To(Equal(4))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'bb';")
			//inserted row
			Expect(result[0]).To(Equal(3))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 2 and b = 'aa';")
			//c is updated
			Expect(result[0]).To(Equal(5))
		})
		It("merge json format multiple rows from kafka into table, match columns with condition then update, otherwise insert", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2),(2, 'aa', 6);")
			messages := []string{`{"x": 1, "y": "aa", "z": 4}`, `{"x": 1, "y": "bb", "z": 3}`, `{"x": 10, "y": "bb", "z": 20}`, `{"x": 2, "y": "aa", "z": 5}`}

			configFile := GetConfigPath("simple_correct_merge_json_condition.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages(messages, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			//c is updated
			Expect(result[0]).To(Equal(4))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'bb';")
			//inserted row
			Expect(result[0]).To(Equal(3))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 10 and b = 'bb';")
			//inserted row
			Expect(result[0]).To(Equal(20))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 2 and b = 'aa';")
			//update condition is not matched, so c has not been updated
			Expect(result[0]).To(Equal(6))
		})
		It("merge json format multiple rows from kafka into table, match columns with condition then update, otherwise insert with filter", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2),(2, 'aa', 6);")
			messages := []string{`{"x": 1, "y": "aa", "z": 4}`, `{"x": 1, "y": "bb", "z": 3}`, `{"x": 10, "y": "bb", "z": 20}`, `{"x": 2, "y": "aa", "z": 5}`}

			configFile := GetConfigPath("simple_correct_merge_json_cond_filter.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages(messages, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			//c is updated
			Expect(result[0]).To(Equal(4))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'bb';")
			//inserted row
			Expect(result[0]).To(Equal(3))
			result = make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 10 and b = 'bb';")
			Expect(err).To(Succeed())
			//not inserted, due to filter
			Expect(len(result)).To(Equal(0))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 2 and b = 'aa';")
			//update condition is not matched, so c has not been updated
			Expect(result[0]).To(Equal(6))
		})
	})
	Describe("kafka loader merge column mapping tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_3_columns;")
			DropHistoryTables(TestdbConn)
		})
		It("match column is not included in mapping field", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2);")
			messages := []string{"1,aa,4", "1,bb,3"}

			configFile := GetConfigPath("end2end_test_no_match_column_mapping.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages(messages, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			Expect(result[0]).To(Equal(104))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'bb';")
			Expect(result[0]).To(Equal(103))
		})
		It("update column is not included in mapping field", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2), (2, 'bb', 3);")
			messages := []string{"1,aa,4", "2,aa,5", "3,cc,6"}

			configFile := GetConfigPath("end2end_test_no_match_column_mapping.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages(messages, config)

			out, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), out)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			Expect(result[0]).To(Equal(104))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 2 and b = 'aa';")
			Expect(result[0]).To(Equal(105))
			result = result[:0]
			_ = TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 3 and b = 'cc';")
			Expect(result[0]).To(Equal(106))
		})
	})
})
