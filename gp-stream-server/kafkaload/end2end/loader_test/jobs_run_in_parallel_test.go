package load

import (
	"fmt"
	"strings"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpss can run multiple jobs in parallel", func() {
	var baseoffset int64
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl2_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_int;")
		DropHistoryTables(TestdbConn)
		TruncateTopic("127.0.0.1:9092", "test1", []int32{0})
		baseoffset = GetPartitionOffset("127.0.0.1:9092", "test1", 0)
	})

	It("Run 2 correct gpkafka load jobs", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl2_1_column_text(c1 TEXT);")

		configFile1 := GetConfigPath("simple_correct.yml")
		config1 := ParseConfigForTest(configFile1)
		configFile2 := GetConfigPath("simple_correct_job_2.yml")

		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Source.Brokers, config1.Source.Topic, int32(0), kafka.OffsetBeginning)
		//To wait job to be free instead of sleeping for some seconds
		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		//config2 := ParseConfigForTest(configFile2)
		ctrl2 := Loader.KafkaLoader(configFile2)
		jobID2 := ctrl2.JobID()

		WaitForKafkaPartitionEOF(ctrl1.JobName(), 0, baseoffset+int64(numLines))
		WaitForKafkaPartitionEOF(ctrl2.JobName(), 0, baseoffset+int64(numLines))

		out, err := ctrl1.Wait()
		Expect(err).To(BeNil(), out)
		out, err = ctrl2.Wait()
		Expect(err).To(BeNil(), out)
		result := make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))
		result = make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl2_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))

		job1Stopped := WaitStatus(jobID1, job.JobStoppedMsg, 10)
		job2Stopped := WaitStatus(jobID2, job.JobStoppedMsg, 10)
		Expect(job1Stopped).To(BeTrue())
		Expect(job2Stopped).To(BeTrue())
	})

	It("Run one correct and one error gpkafka load jobs", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_int(c1 INT);")

		configFile1 := GetConfigPath("simple_correct.yml")
		config1 := ParseConfigForTest(configFile1)

		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		configFile2 := GetConfigPath("simple_correct_int.yml")
		ctrl2 := Loader.KafkaLoader(configFile2)
		defer func() {
			_, _ = ctrl2.Wait()
		}()
		jobID2 := ctrl2.JobID()

		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Source.Brokers, config1.Source.Topic, int32(0), kafka.OffsetBeginning)
		//To wait job to be free instead of sleeping for some seconds
		WaitForKafkaPartitionEOF(ctrl1.JobName(), 0, baseoffset+int64(numLines))

		out, err := ctrl1.Wait()
		Expect(err).To(BeNil(), out)
		result := make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))
		result = make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_int")
		Expect(err).To(Succeed())
		Expect(result[0]).To(Equal(0))

		output, _ := KafkaStop(jobID2)
		Expect(strings.Contains(strings.ToLower(output), "segment reject limit reached")).To(BeTrue())

		job1Stopped := WaitStatus(jobID1, job.JobStoppedMsg, 10)
		job2Stopped := WaitStatus(jobID2, job.JobErrorMsg, 10)
		Expect(job1Stopped).To(BeTrue())
		Expect(job2Stopped).To(BeTrue())
	})

	It("One config just can be run by one job at the same time with the same name", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile1 := GetConfigPath("simple_correct.yml")
		config1 := ParseConfigForTest(configFile1)
		//write message to topic1
		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Source.Brokers, config1.Source.Topic, int32(0), kafka.OffsetBeginning)
		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		//Commit second job to run the same config
		output, err := Loader.KafkaLoaderEndEOF(configFile1, Name(jobID1))
		Expect(err).NotTo(BeNil())
		gplog.Debug(output)
		Expect(output).To(ContainSubstring(fmt.Sprintf("A job named %s with same config is already running", ctrl1.JobName())))

		//To wait job to be free instead of sleeping for some seconds
		WaitForKafkaPartitionEOF(ctrl1.JobName(), 0, baseoffset+int64(numLines))

		out, err := ctrl1.Wait()
		Expect(err).To(BeNil(), out)
		result := make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))

		job1Stopped := WaitStatus(jobID1, job.JobStoppedMsg, 10)
		Expect(job1Stopped).To(BeTrue())
	})

	It("One config just can be run by one job at the same time without the same name", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile1 := GetConfigPath("simple_correct.yml")
		config1 := ParseConfigForTest(configFile1)
		//write message to topic1
		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Source.Brokers, config1.Source.Topic, int32(0), kafka.OffsetBeginning)
		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		//Commit second job to run the same config
		output, err := Loader.KafkaLoaderEndEOF(configFile1, Name(job.NewJobID()))
		Expect(err).NotTo(BeNil())
		gplog.Debug(output)
		Expect(output).To(ContainSubstring(fmt.Sprintf("A job named %v with same config is already running", ctrl1.JobName())))

		//To wait job to be free instead of sleeping for some seconds
		WaitForKafkaPartitionEOF(ctrl1.JobName(), 0, baseoffset+int64(numLines))

		out, err := ctrl1.Wait()
		Expect(err).To(BeNil(), out)
		result := make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))

		job1Stopped := WaitStatus(jobID1, job.JobStoppedMsg, 10)
		Expect(job1Stopped).To(BeTrue())
	})

	It("Run 2 correct gpkafka load jobs, with the same target table and different topics", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		DropExternalTables(TestdbConn)
		TruncateTopic("127.0.0.1:9092", "test2", []int32{0, 1})
		var test2Offset [2]int64
		test2Offset[0] = GetPartitionOffset("127.0.0.1:9092", "test2", 0)
		test2Offset[1] = GetPartitionOffset("127.0.0.1:9092", "test2", 1)

		configFile1 := GetConfigPath("simple_correct_v2.yml")
		config1 := ParseConfigForTest(configFile1)
		configFile2 := GetConfigPath("simple_correct_2_parts_v2.yml")
		config2 := ParseConfigForTest(configFile2)

		numLines := 1000
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, 0, j)
		}
		WriteToTopic(messages, config1.Source.Brokers, config1.Source.Topic, int32(0), kafka.OffsetBeginning)
		WriteToTopic(messages, config2.Source.Brokers, config2.Source.Topic, int32(0), kafka.OffsetBeginning)
		WriteToTopic(messages, config2.Source.Brokers, config2.Source.Topic, int32(1), kafka.OffsetBeginning)

		//To wait job to be free instead of sleeping for some seconds
		ctrl1 := Loader.KafkaLoader(configFile1)
		jobID1 := ctrl1.JobID()

		//config2 := ParseConfigForTest(configFile2)
		ctrl2 := Loader.KafkaLoader(configFile2)
		jobID2 := ctrl2.JobID()

		WaitForKafkaPartitionEOF(ctrl1.JobName(), 0, baseoffset+int64(numLines))
		WaitForKafkaPartitionEOF(ctrl2.JobName(), 0, test2Offset[0]+int64(numLines))
		WaitForKafkaPartitionEOF(ctrl2.JobName(), 1, test2Offset[1]+int64(numLines))

		out, err := ctrl1.Wait()
		Expect(err).To(BeNil(), out)
		out, err = ctrl2.Wait()
		Expect(err).To(BeNil(), out)
		result := make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines * 3))
		result = make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) FROM pg_class c where c.relname LIKE 'gpkafkaloadext_%%';"))
		Expect(result[0]).To(Equal(2))

		job1Stopped := WaitStatus(jobID1, job.JobStoppedMsg, 10)
		job2Stopped := WaitStatus(jobID2, job.JobStoppedMsg, 10)
		Expect(job1Stopped).To(BeTrue())
		Expect(job2Stopped).To(BeTrue())
	})
})
