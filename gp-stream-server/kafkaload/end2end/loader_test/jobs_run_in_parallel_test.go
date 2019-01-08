package load

import (
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	//"github.com/greenplum-db/gp-common-go-libs/gplog"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpss can run multiple jobs in parallel", func() {
	const kafkaProduceTimeOut time.Duration = 3 * time.Second
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl2_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_int;")
		DropHistoryTables(TestdbConn.Connection())
		TruncateTopic("127.0.0.1:9092", "test1", []int32{0})
	})

	It("Run 2 correct gpkafka load jobs", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl2_1_column_text(c1 TEXT);")

		configFile1 := GetConfigPath("simple_correct.yml")
		config1 := ParseConfig(configFile1)

		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		configFile2 := GetConfigPath("simple_correct_job_2.yml")
		//config2 := ParseConfig(configFile2)
		ctrl2 := Loader.KafkaLoader(configFile2)
		jobID2 := ctrl2.JobID()

		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Kafka.Input.Source.Brokers, config1.Kafka.Input.Source.Topic, int32(0), kafka.OffsetBeginning)
		//To wait job to be free instead of sleeping for some seconds
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))
		result = make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl2_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))

		KafkaStop(jobID1)
		KafkaStop(jobID2)

		job1Stopped := WaitStatus(jobID1, "Stopped", 10)
		job2Stopped := WaitStatus(jobID2, "Stopped", 10)
		Expect(job1Stopped).To(BeTrue())
		Expect(job2Stopped).To(BeTrue())
	})

	It("Run one correct and one error gpkafka load jobs", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_int(c1 INT);")

		configFile1 := GetConfigPath("simple_correct.yml")
		config1 := ParseConfig(configFile1)

		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		configFile2 := GetConfigPath("simple_correct_int.yml")
		ctrl2 := Loader.KafkaLoader(configFile2)
		jobID2 := ctrl2.JobID()

		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Kafka.Input.Source.Brokers, config1.Kafka.Input.Source.Topic, int32(0), kafka.OffsetBeginning)
		//To wait job to be free instead of sleeping for some seconds
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))
		result = make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_int"))
		Expect(result[0]).To(Equal(0))

		KafkaStop(jobID1)
		output, _ := KafkaStop(jobID2)
		Expect(strings.Contains(output, "Segment reject limit reached. Aborting operation")).To(BeTrue())

		job1Stopped := WaitStatus(jobID1, "Stopped", 10)
		job2Stopped := WaitStatus(jobID2, "Error", 10)
		Expect(job1Stopped).To(BeTrue())
		Expect(job2Stopped).To(BeTrue())
	})

	It("One config just can be run by one job at the same time", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile1 := GetConfigPath("simple_correct.yml")
		config1 := ParseConfig(configFile1)
		//write message to topic1
		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Kafka.Input.Source.Brokers, config1.Kafka.Input.Source.Topic, int32(0), kafka.OffsetBeginning)
		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		//Commit second job to run the same config
		ctrl2 := Loader.KafkaLoader(configFile1)
		output, _ := ctrl2.Wait()
		gplog.Debug(output)
		Expect(strings.Contains(output, fmt.Sprintf("A job is running this config"))).To(BeTrue())

		//To wait job to be free instead of sleeping for some seconds
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))

		KafkaStop(jobID1)
		job1Stopped := WaitStatus(jobID1, "Stopped", 10)
		Expect(job1Stopped).To(BeTrue())
	})
})
