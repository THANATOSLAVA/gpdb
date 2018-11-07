package end2end

import (
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	//"github.com/greenplum-db/gp-common-go-libs/gplog"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
)

var _ = Describe("gpss can run multiple jobs in parallel", func() {
	const kafkaProduceTimeOut time.Duration = 3 * time.Second
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl2_1_column_text;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_int;")
		dropHistoryTables(testdbConn.Connection())
		truncateTopic("127.0.0.1:9092", "test1", []int32{0})
	})

	It("Run 2 correct gpkafka load jobs", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl2_1_column_text(c1 TEXT);")

		configFile1 := getConfigPath("simple_correct.yml")
		config1 := ParseConfig(configFile1)

		_, jobID1, _ := kafkaLoader(configFile1)

		configFile2 := getConfigPath("simple_correct_job_2.yml")
		//config2 := ParseConfig(configFile2)
		_, jobID2, _ := kafkaLoader(configFile2)

		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		writeToTopic(messages, config1.Kafka.Input.Source.Brokers, config1.Kafka.Input.Source.Topic, int32(0), kafka.OffsetBeginning)
		//To wait job to be free instead of sleeping for some seconds
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))
		result = make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl2_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))

		kafkaStop(jobID1)
		kafkaStop(jobID2)

		job1Stopped := waitStatus(jobID1, "Stopped", 10)
		job2Stopped := waitStatus(jobID2, "Stopped", 10)
		Expect(job1Stopped).To(BeTrue())
		Expect(job2Stopped).To(BeTrue())
	})

	It("Run one correct and one error gpkafka load jobs", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_int(c1 INT);")

		configFile1 := getConfigPath("simple_correct.yml")
		config1 := ParseConfig(configFile1)

		_, jobID1, _ := kafkaLoader(configFile1)

		configFile2 := getConfigPath("simple_correct_int.yml")
		//config2 := ParseConfig(configFile2)
		_, jobID2, _ := kafkaLoader(configFile2)

		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		writeToTopic(messages, config1.Kafka.Input.Source.Brokers, config1.Kafka.Input.Source.Topic, int32(0), kafka.OffsetBeginning)
		//To wait job to be free instead of sleeping for some seconds
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))
		result = make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_int"))
		Expect(result[0]).To(Equal(0))

		kafkaStop(jobID1)
		output, _ := kafkaStop(jobID2)
		Expect(strings.Contains(output, "Segment reject limit reached. Aborting operation")).To(BeTrue())

		job1Stopped := waitStatus(jobID1, "Stopped", 10)
		job2Stopped := waitStatus(jobID2, "Error", 10)
		Expect(job1Stopped).To(BeTrue())
		Expect(job2Stopped).To(BeTrue())
	})

	It("One config just can be run by one job at the same time", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile1 := getConfigPath("simple_correct.yml")
		config1 := ParseConfig(configFile1)
		//write message to topic1
		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		writeToTopic(messages, config1.Kafka.Input.Source.Brokers, config1.Kafka.Input.Source.Topic, int32(0), kafka.OffsetBeginning)
		_, jobID1, _ := kafkaLoader(configFile1)

		//Commit second job to run the same config
		output, _, _ := kafkaLoader(configFile1)
		Expect(strings.Contains(output, fmt.Sprintf("Job %s is running this config", jobID1))).To(BeTrue())

		//To wait job to be free instead of sleeping for some seconds
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))

		kafkaStop(jobID1)
		job1Stopped := waitStatus(jobID1, "Stopped", 10)
		Expect(job1Stopped).To(BeTrue())
	})
})
