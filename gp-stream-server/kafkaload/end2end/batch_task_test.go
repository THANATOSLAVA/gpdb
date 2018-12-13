package end2end

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("Batch task test", func() {

	Describe("Batch task is executed", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_task;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "create table tbl_1_column_text(c1 text);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "create table tbl_task(c1 int);")
			DropHistoryTables(testdbConn.Connection())
		})

		It("Batches exactly divide by batch interval. 4999 lines and one eof message. 25 btaches, expect 5 batch tasks executed", func() {
			numLines := 4999
			testString := "test string"

			configFile := getConfigPath("end2end_test_task_correct.yml")
			config := ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			_, err := KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
			result = result[:0]
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_task;"))
			Expect(result[0]).To(Equal(5))
		})

		It("If the job is done and the num of batches remained is less than batch interval, we also execute a task for it.", func() {
			numLines := 5700
			testString := "test string"
			configFile := getConfigPath("end2end_test_task_correct.yml")
			config := ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			_, err := KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
			result = result[:0]
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_task;"))
			Expect(result[0]).To(Equal(6))
		})

		It("Only one batch is executed", func() {
			configFile := getConfigPath("end2end_test_task_correct.yml")
			config := ParseConfig(configFile)
			TruncateTopic(config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, []int32{0})
			_, err := KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_task;"))
			Expect(result[0]).To(Equal(1))
		})

		It("gpkafka panic", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "create table tbl_int(c1 int);")
			configFile := getConfigPath("end2end_test_task_job_panic.yml")
			numLines := 400
			testString := "test string"
			config := ParseConfig(configFile)
			messages := make([]string, numLines*2)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d", i)
			}
			for i := numLines - 1; i < numLines*2; i++ {
				messages[i] = fmt.Sprintf("%s %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			_, err := KafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_task;"))
			Expect(result[0]).To(Equal(2))
		})

	})
	Describe("Batch task is not executed", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_task;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "create table tbl_1_column_text(c1 text);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "create table tbl_task(c1 int);")
			DropHistoryTables(testdbConn.Connection())
		})

		It("Batch interval is 0", func() {
			configFile := getConfigPath("end2end_test_task_batch_interval_0.yml")
			_, err := KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_task;"))
			Expect(result[0]).To(Equal(0))
		})

		It("Batch SQL is empty", func() {
			configFile := getConfigPath("end2end_test_task_batch_SQL_empty.yml")
			_, err := KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_task;"))
			Expect(result[0]).To(Equal(0))
		})

	})

	Describe("Batch task fails", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_task;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "create table tbl_1_column_text(c1 text);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "create table tbl_task(c1 int);")
			DropHistoryTables(testdbConn.Connection())
		})

		It("Batch task fails", func() {
			numLines := 5700
			testString := "test string"
			configFile := getConfigPath("end2end_test_task_incorrect.yml")
			config := ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			output, _ := KafkaLoaderEndEOF(configFile)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(1000))
			Expect(strings.Contains(output, "Failed to execute task")).To(BeTrue())
			//expect task fail and rollback
			result = result[:0]
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_task;"))
			Expect(result[0]).To(Equal(0))
		})
	})
})
