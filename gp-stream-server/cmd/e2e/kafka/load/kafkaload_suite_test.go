package kafkaload_test

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"testing"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	tutil "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	loader           testutil.JobLoader
	gpsscmd          *exec.Cmd
	testdb           db.GPDBConnection
	brokerPort       = 9092
	brokers          = fmt.Sprintf("127.0.0.1:%d", brokerPort)
	connectionCount  = 0
)

func TestLoad(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Load Suite")
}

const gpformatterUDF = `CREATE OR REPLACE FUNCTION formatter_in() RETURNS record
AS '$libdir/gpformatter.so', 'formatter_import'
LANGUAGE C STABLE;`

var _ = BeforeSuite(func() {
	testutil.CreateTopic("test", 1, brokers)
	testutil.CreateTopic("test1", 1, brokers)
	testutil.CreateTopic("test3", 3, brokers)
	testutil.CreateTopic("test4", 3, brokers)
	testutil.CreateTopic("test5", 3, brokers)
	testdb = testutil.OpenTestDbConnection()
	var err error
	gpsscmd, err = testutil.StartDefaultGpssServerNoOutput(totalCtx, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())

	testutil.AssertQueryRuns(testdb, gpformatterUDF)
	testutil.AssertQueryRuns(testdb, "CREATE SCHEMA IF NOT EXISTS target_schema;")
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
	testdb.Close()
	endAll()
})

var _ = BeforeEach(func() {
	var err error
	loader, err = testutil.GetLoader()
	Expect(err).NotTo(HaveOccurred())

	// count connections before we run each test
	connectionCount, err = testutil.CountConnections(gpsscmd.Process.Pid, brokerPort)
	Expect(err).NotTo(HaveOccurred())

	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)

	// count connections after we run each test
	connectionCountAfterTest, err := testutil.CountConnections(gpsscmd.Process.Pid, brokerPort)
	Expect(err).NotTo(HaveOccurred())
	if connectionCount != connectionCountAfterTest {
		fmt.Println("connection leak detected ")
	}
	Expect(connectionCount).To(Equal(connectionCountAfterTest))
})

var _ = Describe("kafkaload end to end integration tests", func() {
	Describe("ForeignSourceKafka transaction", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testutil.DropKafkaHistoryTables(testdb)
		})
		It("Load single transaction with exact batch size, control message only in next batch", func() {
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic(brokers, "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)

			configFile := testutil.GetTestDataPath("simple_correct.yml")
			configData, err := os.ReadFile(configFile)
			Expect(err).To(BeNil())
			jc, err := parse.OmniParseToJobConfig(configData)
			Expect(err).To(BeNil())
			Expect(jc.ForeignSourceKafka).NotTo(BeNil())
			historyTable := jc.ForeignSourceKafka.NewDefaultHistoryTableProvider().GetHistoryTable()
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
			offsets := make([]int64, 0)
			err = testdb.Select(&offsets, "SELECT endoffset - beginoffset from "+historyTable+" order by starttime")
			Expect(err).To(BeNil())
			// Need to have 2 records, 1 for first batch of 1000 messages, 1 for hidden control message
			Expect(len(offsets)).To(Equal(2))
			Expect(offsets[0]).To(Equal(int64(numLines)))
			Expect(offsets[1]).To(Equal(int64(1)))
		})
		It("Load multiple transaction", func() {
			numLines := 1111
			transactions := 5
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic(brokers, "test1", []int32{0})
			for i := 0; i < transactions; i++ {
				testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			}

			configFile := testutil.GetTestDataPath("simple_correct.yml")
			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(transactions * numLines))
		})
		It("Skip messages in aborted transaction", func() {
			numLines := 1111
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic(brokers, "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, false)
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)

			configFile := testutil.GetTestDataPath("simple_correct.yml")
			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())

			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines * 2))
		})

		table.DescribeTable("Load message in transaction, truncate topic, then load again", func(file string) {
			numLines := 1111
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			ctx := context.Background()
			_, _ = testutil.StopAll(ctx)
			flag := testutil.WithAll(testutil.EmptyFlag())
			_, _ = testutil.RunCliRemove(ctx, flag)
			testutil.TruncateTopic(brokers, "test1", []int32{0})
			committed := testutil.GetCommitted(brokers, "gpsse2e", "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			configFile := testutil.GetTestDataPath(file)
			_, out, _ := testutil.GpsscliLoad(context.Background(), configFile)
			id, ok := testutil.FetchJobID(string(out))
			Expect(ok).To(BeTrue())
			_, _ = testutil.WaitJob(context.Background(), id)

			testutil.TruncateTopic(brokers, "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			_, out, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			id, ok = testutil.FetchJobID(string(out))
			Expect(ok).To(BeTrue())
			_, _ = testutil.WaitJob(context.Background(), id)
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines * 2))
			committed2 := testutil.GetCommitted(brokers, "gpsse2e", "test1", []int32{0})
			checkCommittedOffset(committed, committed2, (numLines+1)*2) // there are 2 control messages
		},
			table.Entry("default consistency", "simple_correct.yml"),
			table.Entry("at-least consistency", "simple_correct_at_least.yml"),
			table.Entry("at-most consistency", "simple_correct_at_most.yml"),
			table.Entry("none consistency", "simple_correct_none.yml"),
			table.Entry("strong consistency", "simple_correct_strong.yml"),
		)

		table.DescribeTable("Load message in transaction, skip abort message, truncate topic, then load again", func(file string) {
			numLines := 1111
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			_, _ = testutil.StopAll(context.Background())
			testutil.TruncateTopic(brokers, "test1", []int32{0})
			committed := testutil.GetCommitted(brokers, "gpsse2e", "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, false)
			configFile := testutil.GetTestDataPath(file)
			_, out, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed(), string(out))
			id, ok := testutil.FetchJobID(string(out))
			Expect(ok).To(BeTrue())
			_, _ = testutil.WaitJob(context.Background(), id)

			testutil.TruncateTopic(brokers, "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			_, out, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed(), string(out))
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines * 2))
			committed2 := testutil.GetCommitted(brokers, "gpsse2e", "test1", []int32{0})
			checkCommittedOffset(committed, committed2, (numLines+1)*3) // include aborted transaction and control messages
		},
			table.Entry("default consistency", "simple_correct.yml"),
			table.Entry("at-least consistency", "simple_correct_at_least.yml"),
			table.Entry("at-most consistency", "simple_correct_at_most.yml"),
			table.Entry("none consistency", "simple_correct_none.yml"),
			table.Entry("strong consistency", "simple_correct_strong.yml"),
		)

		It("Read message in abort transaction use read_uncommitted as isolation.level", func() {
			numLines := 1111

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic(brokers, "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, false)
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			configFile := testutil.GetTestDataPath("simple_correct_read_uncommitted.yml")
			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines * 3))
		})

		It("Control message only batch", func() {
			numLines := 1111

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic(brokers, "test1", []int32{0})
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, true)
			testutil.WriteToTopicInTransaction(messages, brokers, "test1", 0, false)

			configFile := testutil.GetTestDataPath("simple_correct_read_uncommitted.yml")
			ctx := context.Background()
			cmdarg := testutil.EmptyFlag()
			jobid := testutil.NewJobID()
			cmdarg = testutil.WithArgument(cmdarg, configFile)
			cmdarg = testutil.WithJobName(cmdarg, jobid)
			_, _ = testutil.RunCliLoad(ctx, cmdarg)

			// Produce data message immediately, but delay the transaction abort control message
			// by 5 seconds. Since job yaml has MINIMAL_INTERVAL configured as 200 milliseconds,
			// batch will finish after EOF, before the delay timer expires.
			// Then after delay passed, a single control messages is produced, creating a control
			// message only batch.
			testutil.WriteToTopicInTransactionDeloyAbort(messages, brokers, "test1", 0, time.Second*3)

			cmdarg = testutil.EmptyFlag()
			cmdarg = testutil.WithArgument(cmdarg, jobid)
			_, _ = testutil.RunCliStop(ctx, cmdarg)
			_, _ = testutil.WaitJob(ctx, jobid)

			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines * 3))

			configData, err := os.ReadFile(configFile)
			Expect(err).To(BeNil())
			jc, err := parse.OmniParseToJobConfig(configData)
			Expect(err).To(BeNil())
			Expect(jc.ForeignSourceKafka).NotTo(BeNil())
			historyTable := jc.ForeignSourceKafka.NewDefaultHistoryTableProvider().GetHistoryTable()
			offsets := make([]int64, 0)
			err = testdb.Select(&offsets, "SELECT endoffset - beginoffset from "+historyTable+" order by starttime")
			Expect(err).To(BeNil())

			// Last batch due to job stop has no message
			Expect(offsets[len(offsets)-1]).To(Equal(int64(0)))
			// Control message only batch
			Expect(offsets[len(offsets)-2]).To(Equal(int64(1)))

			count := int64(0)
			for _, o := range offsets {
				count += o
			}
			// Include messages and 3 control messages
			Expect(count).To(Equal(int64((numLines + 1) * 3)))
		})
	})

	Describe("metadata test", func() {
		It("load value with metadata", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint(k text, v text, p int, o bigint, t text);")
			configFile := testutil.GetTestDataPath("end2end_kafka_key_value_meta.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				key := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
				}
				testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			result := []struct {
				K string
				V string
				P int
				O int64
				T string
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_text_int_bigint;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
			messageCount := make([]int, numPartitions)
			for _, r := range result {
				// We are truncating the topic every time, so it's not started from 0.

				offset := r.O - beginOffsets[r.P]
				Expect(r.K).To(Equal(fmt.Sprintf("key%v", offset)))
				Expect(r.V).To(Equal(fmt.Sprintf("value%v", offset)))
				Expect(r.T).To(Equal(source.Topic))
				messageCount[r.P]++
			}
			for i := 0; i < numPartitions; i++ {
				Expect(messageCount[i]).To(Equal(numLines))
			}
		})

		table.DescribeTable("merge with metadata, using partition and offset as order column", func(file string) {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_kafka_merge;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_merge(pk int, data text, key text, p int, o bigint);")
			configFile := testutil.GetTestDataPath(file)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				key := make([]string, numLines)
				// Generate 1000 lines of sample data
				for i := 0; i < numLines; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"pk": %d, "data": "value%d"}`, i+part*numLines, i)
				}
				testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)

				// Update the first 500 lines with value*2
				for i := 0; i < numLines/2; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"pk": %d, "data": "value%d"}`, i+part*numLines, i*2)
				}
				testutil.WriteToTopicWithKey(messages[:numLines/2], key[:numLines/2], source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			result := []struct {
				PK   int
				Data string
				Key  string
				P    int
				O    int64
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_kafka_merge;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
			for _, r := range result {
				offset := r.O - beginOffsets[r.P]
				if r.PK%numLines < numLines/2 {
					// Value of first half is doubled, offset is 1000+
					// This part is produced after the first 1000 mesages.
					offset -= int64(numLines)
					Expect(r.Data).To(Equal(fmt.Sprintf("value%v", offset*2)))
					Expect(r.Key).To(Equal(fmt.Sprintf("key%v", offset)))
				} else {
					Expect(r.Key).To(Equal(fmt.Sprintf("key%v", offset)))
					Expect(r.Data).To(Equal(fmt.Sprintf("value%v", offset)))
				}
			}

		},
			table.Entry("config v2", "end2end_kafka_merge_key_value_meta.yml"),
			table.Entry("config v3", "v3_end2end_kafka_merge_key_value_meta.yml"),
		)

		It("test metadata with timestamp, using timestamp as order column, merge mode", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint_timestamp;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint_timestamp(pk int, data text, key text, t bigint);")
			configFile := testutil.GetTestDataPath("end2end_kafka_merge_meta_with_timestamp.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			beginOffsets := make([]int64, numPartitions)

			beginTime := time.Now().UnixMilli()

			for part := 0; part < numPartitions; part++ {
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				key := make([]string, numLines)
				// Generate 100 lines of sample data
				for i := 0; i < numLines; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"pk": %d, "data": "value%d"}`, i+part*numLines, i)
				}
				testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)

				// Update the first 50 lines with value*2
				for i := 0; i < numLines/2; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"pk": %d, "data": "value%d"}`, i+part*numLines, i*2)
				}
				testutil.WriteToTopicWithKey(messages[:numLines/2], key[:numLines/2], source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			result := []struct {
				PK   int
				Data string
				Key  string
				T    int64
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_text_int_bigint_timestamp;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))

			endTime := time.Now().UnixMilli()

			for _, r := range result {
				Expect(r.T < endTime && r.T > beginTime).To(Equal(true))
			}
		})

		It("test metadata with timestamp, using timestamp as order column, insert mode", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint_timestamp;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint_timestamp(pk int, data text, key text, t bigint);")
			configFile := testutil.GetTestDataPath("end2end_kafka_insert_meta_with_timestamp.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			beginOffsets := make([]int64, numPartitions)

			beginTime := time.Now().UnixMilli()

			for part := 0; part < numPartitions; part++ {
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				key := make([]string, numLines)
				// Generate 100 lines of sample data
				for i := 0; i < numLines; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"pk": %d, "data": "value%d"}`, i+part*numLines, i)
				}
				testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			result := []struct {
				PK   int
				Data string
				Key  string
				T    int64
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_text_int_bigint_timestamp;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))

			endTime := time.Now().UnixMilli()

			for _, r := range result {
				Expect(r.T < endTime && r.T > beginTime).To(Equal(true))
			}
		})

		table.DescribeTable("merge mode, using none-column expression as order column", func(file string) {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_order_by;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_order_by(id bigint, c1 bigint);")
			testutil.AssertQueryRuns(testdb, "insert into tbl_order_by values(1,1),(2,2);")
			configFile := testutil.GetTestDataPath(file)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})

			var messages []string
			messages = append(messages, fmt.Sprintf("%d,%d,%s", 1, 10, "abcd"))
			messages = append(messages, fmt.Sprintf("%d,%d,%s", 1, 11, "abcdef"))
			messages = append(messages, fmt.Sprintf("%d,%d,%s", 2, 10, "abcdef"))
			messages = append(messages, fmt.Sprintf("%d,%d,%s", 2, 11, "abcd"))
			testutil.WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, false)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			var result []struct {
				Id int
				C1 int
			}
			err = testdb.Select(&result, "SELECT * from tbl_order_by order by id;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(2))
			for _, r := range result {
				if r.Id == 1 {
					Expect(r.C1).To(Equal(11))
				} else {
					Expect(r.C1).To(Equal(10))
				}
			}
		},
			table.Entry("config v2", "end2end_kafka_merge_order_by_none_column_expression.yml"),
		)
	})
	Describe("staging table and expression error recover", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_int_bigint(pk int, data int, key text, p int, o bigint);")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS target_schema.tbl_int_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE target_schema.tbl_int_int_bigint(pk int, data int, key text, p int, o bigint);")
			testutil.DropKafkaHistoryTables(testdb)
			testutil.DropExternalTables(testdb)
		})
		table.DescribeTable("exceed error limit, fail immediately, no error redirect", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			produceBadJsonData(source.Brokers, source.Topic, 0, numLines)
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(MatchRegexp("pq: [Ss]egment reject limit reached"))

			var count []int
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(0))

			count = count[:0]

			err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(0))
		},
			table.Entry("config v3", "end2end_kafka_merge_error_redirect.yml"),
			table.Entry("config v2", "end2end_kafka_merge_error_redirect_v2.yml"),
		)
		table.DescribeTable("good json data with expression error, redirect to backup table", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			pk := produceData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			bad := int(conf.ForeignSourceKafka.Commit.MaxRow)
			good := numLines*numPartitions - bad
			// The first batch will fail and be redirect to backup table.
			// After the first batch data load as normal.
			var count []int
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))

			count = count[:0]

			err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(bad))

			// Produce some data and load again, should reuse backup table
			produceData(source.Brokers, source.Topic, pk, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			// target table has twice good data
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good * 2))

			// backup table has twice bad data
			count = count[:0]
			err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(bad * 2))
		},
			table.Entry("config v3", "end2end_kafka_merge_error_redirect.yml"),
			table.Entry("config v2", "end2end_kafka_merge_error_redirect_v2.yml"),
		)

		table.DescribeTable("within error limit, has expression error, redirect valid json to backup table", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numBadLines := 5
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			produceBadJsonData(source.Brokers, source.Topic, 0, numBadLines)
			produceData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			bad := int(conf.ForeignSourceKafka.Commit.MaxRow) - numBadLines
			good := numLines*numPartitions - bad
			// The first batch will fail and be redirect to backup table.
			// After the first batch data load as normal.
			var count []int
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))

			count = count[:0]

			err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(bad))

			extTables, err := tutil.GetExternalTables(testdb)
			Expect(err).To(BeNil())
			Expect(len(extTables)).To(Equal(1))

			location := []string{}
			extTableName := db.GetQuotedSchemaTable(extTables[0].Schemaname, extTables[0].Tablename)
			q := fmt.Sprintf("SELECT filename FROM gp_read_error_log('%s')", extTableName)
			err = testdb.Select(&location, q)
			Expect(err).To(BeNil())
			Expect(len(location)).To(Equal(numBadLines))
			pattern := fmt.Sprintf(`\[{"partition": 0, "offset": \d*, "topic": "%s", "timestamp": \d*}]`, source.Topic)
			r := regexp.MustCompile(pattern)
			for _, l := range location {
				Expect(r.MatchString(l)).To(BeTrue())
			}
		},
			table.Entry("config v3", "end2end_kafka_merge_error_redirect.yml"),
			table.Entry("config v2", "end2end_kafka_merge_error_redirect_v2.yml"),
		)

		table.DescribeTable("within error limit, has expression error, redirect valid json to backup table, auto recovery", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			workSchema := conf.ForeignSourceKafka.GetMetaSchema()
			targetSchema := conf.ForeignSourceKafka.GetKafkaOutputSchema()
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())
			backupTable := db.GetQuotedSchemaTable(workSchema, backup)
			targetTable := db.GetQuotedSchemaTable(targetSchema, "tbl_int_int_bigint")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backupTable)

			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numBadLines := 5
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			committed := testutil.GetCommitted(source.Brokers, "gpsse2e", source.Topic, []int32{0, 1, 2})
			produceBadJsonData(source.Brokers, source.Topic, 0, numBadLines)

			// One message with expression error
			pk := produceData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			// One message with expression error
			produceData(source.Brokers, source.Topic, pk, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			bad := 2
			good := numLines*numPartitions*2 - bad

			var count []int
			err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", targetTable))
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))

			version, err := testdb.GetGPDBVersion()
			Expect(err).To(BeNil())
			if version.Major >= 6 {
				var msg []string
				err = testdb.Select(&msg, fmt.Sprintf("SELECT gpss_expression_error from %s;", backupTable))
				Expect(err).To(BeNil())
				Expect(len(msg)).To(Equal(bad))
				m, err := regexp.MatchString("invalid input syntax for .*integer: \"aaa\"", msg[0])
				Expect(m).To(BeTrue())
				Expect(err).To(Succeed())
			} else {
				count = count[:0]
				err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backupTable))
				Expect(err).To(BeNil())
				Expect(count[0]).To(Equal(bad))
			}
			committed2 := testutil.GetCommitted(source.Brokers, "gpsse2e", source.Topic, []int32{0, 1, 2})
			checkCommittedOffset(committed, committed2, numLines*numPartitions*2+numBadLines)
		},
			table.Entry("config v3", "end2end_kafka_merge_error_redirect_recover.yml"),
			table.Entry("config v2", "end2end_kafka_merge_error_redirect_recover_v2.yml"),
			table.Entry("config v3 with at-least", "end2end_kafka_merge_error_redirect_recover_at_least.yml"),
			table.Entry("config v2 with at-least", "end2end_kafka_merge_error_redirect_recover_v2_at_least.yml"),
			table.Entry("config v3 with schema", "end2end_kafka_merge_error_redirect_recover_target_schema.yml"),
			table.Entry("config v2 with schema", "end2end_kafka_merge_error_redirect_recover_target_schema_v2.yml"),
		)

		It("within error limit, has expression error, redirect all batch first load, recover second load", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_merge_error_redirect.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numBadLines := 5
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			produceBadJsonData(source.Brokers, source.Topic, 0, numBadLines)

			// One message with expression error, redirect all batch data
			pk := produceData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			configFile = testutil.GetTestDataPath("end2end_kafka_merge_error_redirect_recover.yml")
			// One message with expression error, auto recover. Should also recover data from previous batch.
			produceData(source.Brokers, source.Topic, pk, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			bad := 2
			good := numLines*numPartitions*2 - bad

			var count []int
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))

			version, err := testdb.GetGPDBVersion()
			Expect(err).To(BeNil())
			if version.Major >= 6 {
				var msg []string
				err = testdb.Select(&msg, fmt.Sprintf("SELECT gpss_expression_error from %s;", backup))
				Expect(err).To(BeNil())
				Expect(len(msg)).To(Equal(bad))
				m, err := regexp.MatchString("invalid input syntax for .*integer: \"aaa\"", msg[0])
				Expect(m).To(BeTrue())
				Expect(err).To(Succeed())
			} else {
				count = count[:0]
				err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
				Expect(err).To(BeNil())
				Expect(count[0]).To(Equal(bad))
			}
		})

		It("within error limit, has expression error, should fail if auto recovery enabled then disabled", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_merge_error_redirect_recover.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			configFile = testutil.GetTestDataPath("end2end_kafka_merge_error_redirect.yml")
			_, _ = testutil.StopAll(context.Background())
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring(ext.ErrRecoverDisabled))
		})

		table.DescribeTable("within error limit, has expression error, redirect valid json to backup table, auto recovery failed", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numBadLines := 5
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			produceBadJsonData(source.Brokers, source.Topic, 0, numBadLines)

			// One message with expression error
			pk := produceData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _ = testutil.RunCliStop(context.Background(), testutil.WithAll(testutil.EmptyFlag()))
			_, out, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(out))

			// Insert an invalid row into backup table, causing recover to fail.
			q := fmt.Sprintf(`INSERT INTO %s VALUES(NULL, '{"data": "aaa"}', NULL, NULL)`, backup)
			testutil.AssertQueryRuns(testdb, q)
			// One message with expression error
			produceData(source.Brokers, source.Topic, pk, numPartitions, numLines)

			_, _ = testutil.RunCliStop(context.Background(), testutil.WithAll(testutil.EmptyFlag()))
			// skip err, and output here.
			// the behaviors of consume=highlevel is different
			// TODO: we should design new testutil.Loader
			_, _, _ = testutil.GpsscliLoad(context.Background(), configFile)
			bad := 1
			good := numLines*numPartitions - bad

			// Only data from first load in target table
			var count []int
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))
		},
			table.Entry("config v3", "end2end_kafka_merge_error_redirect_recover.yml"),
			table.Entry("config v2", "end2end_kafka_merge_error_redirect_recover_v2.yml"),
		)
	})

	Describe("load partial partitions test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint(k text, v text, p int, o bigint, t text);")
			tutil.DropHistoryTables(testdb)
		})
		table.DescribeTable("load partial partitions of kafka separately", func(file string) {
			configFile := testutil.GetTestDataPath(file)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			parts := config.Source.GetPartitions()
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			beginOffsets := make([]int64, numPartitions)

			// write data to all partitions
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				key := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
				}
				testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_text_int_bigint;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines * len(parts)))
		},
			table.Entry("load single partition", "end2end_kafka_partial_load_single.yml"),
			table.Entry("load partition range", "end2end_kafka_partial_load_range.yml"),
		)

		It("load partial partitions of kafka parallel", func() {
			// start the second gpss on port 5100
			ctx, cancel := context.WithCancel(context.Background())
			sconfig, err := common.GetConfig("")
			Expect(err).To(BeNil())
			sconfig.ListenAddress.Port = 5100
			sconfig.Gpfdist.Port = 8090
			gpsscmd, _, err := testutil.StartGpssServerWithConfig(ctx, sconfig, false)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
			}()

			numPartitions := 3
			//lines per partition
			numLines := 100

			configFile := testutil.GetTestDataPath("end2end_kafka_partial_load_range.yml")
			config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
			source := &config.ForeignSourceKafka.Source
			// truncate topic and get partition offset
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			var test3Offset [3]int64
			test3Offset[0] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 0)
			test3Offset[1] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 1)
			test3Offset[2] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 2)
			// write data to all partitions
			for part := 0; part < numPartitions; part++ {
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
				}
				testutil.WriteToTopic(messages, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			jobID1 := "partialLoad1"
			jobID2 := "partialLoad2"
			// submit job1
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobID1)
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			// submit job2 to gpss server2
			configFile2 := testutil.GetTestDataPath("end2end_kafka_partial_load_single.yml")
			flags = testutil.WithArgument(testutil.EmptyFlag(), configFile2)
			flags = testutil.WithJobName(flags, jobID2)
			flags = testutil.WithGpssPort(flags, "5100")
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			// start job1
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID1)
			_, err = testutil.RunCliStart(cliCtx, flags)
			Expect(err).To(BeNil())
			// start job2
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID2)
			flags = testutil.WithGpssPort(flags, "5100")
			got, err := testutil.RunCliStart(cliCtx, flags)
			Expect(err).To(BeNil(), string(got))
			// wait for job
			serverAddr1 := fmt.Sprintf("%s:%d", "127.0.0.1", 5000)
			serverAddr2 := fmt.Sprintf("%s:%d", "127.0.0.1", sconfig.ListenAddress.Port)
			tutil.WaitForKafkaPartitionEOFByServer(jobID1, 0, test3Offset[0]+int64(numLines), serverAddr1)
			tutil.WaitForKafkaPartitionEOFByServer(jobID1, 1, test3Offset[1]+int64(numLines), serverAddr1)
			tutil.WaitForKafkaPartitionEOFByServer(jobID2, 2, test3Offset[2]+int64(numLines), serverAddr2)

			cmdarg := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
			got, err = testutil.RunCliStop(cliCtx, cmdarg)
			Expect(err).To(BeNil(), string(got))
			cmdarg = testutil.WithArgument(testutil.EmptyFlag(), jobID2)
			cmdarg = testutil.WithGpssPort(cmdarg, "5100")
			got, err = testutil.RunCliStop(cliCtx, cmdarg)
			Expect(err).To(BeNil(), string(got))
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_text_int_bigint;")
			Expect(result[0]).To(Equal(numLines * numPartitions))
		})
	})

	Describe("custom format test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint(k text, v text, p int, o bigint, t text);")
			tutil.DropHistoryTables(testdb)
			tutil.DropExternalTables(testdb)
		})
		It("load key, value with metadata using custom format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_value_meta_custom.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = addLength(fmt.Sprintf("key%d", i))
					messages[i] = addLength(fmt.Sprintf("value%d", i))
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K string
				V string
				P int
				O int64
				T string
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_text_int_bigint;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
			messageCount := make([]int, numPartitions)
			for _, r := range result {
				// We are truncating the topic every time, so it's not started from 0.

				offset := r.O - beginOffsets[r.P]
				Expect(r.K).To(Equal(fmt.Sprintf("key%v", offset)))
				Expect(r.V).To(Equal(fmt.Sprintf("value%v", offset)))
				Expect(r.T).To(Equal(source.Topic))
				messageCount[r.P]++
			}
			for i := 0; i < numPartitions; i++ {
				Expect(messageCount[i]).To(Equal(numLines))
			}
		})

		It("load key, value with metadata using custom format, catch error data", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_value_meta_custom.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines+1)
				key := make([][]byte, numLines+1)
				for i := 0; i < numLines; i++ {
					key[i] = addLength(fmt.Sprintf("key%d", i))
					messages[i] = addLength(fmt.Sprintf("value%d", i))
				}
				// Remove the last byte of a correct message, this should trigger
				// data error in formatter and handled by SREH(error limit).
				errorData := addLength("wrong")
				errorData = errorData[:len(errorData)-1]
				key[numLines] = errorData
				messages[numLines] = errorData
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K string
				V string
				P int
				O int64
				T string
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_text_int_bigint;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
			messageCount := make([]int, numPartitions)
			for _, r := range result {
				// We are truncating the topic every time, so it's not started from 0.

				offset := r.O - beginOffsets[r.P]
				Expect(r.K).To(Equal(fmt.Sprintf("key%v", offset)))
				Expect(r.V).To(Equal(fmt.Sprintf("value%v", offset)))
				Expect(r.T).To(Equal(source.Topic))
				messageCount[r.P]++
			}
			for i := 0; i < numPartitions; i++ {
				Expect(messageCount[i]).To(Equal(numLines))
			}

			extTables, err := tutil.GetExternalTables(testdb)
			Expect(err).To(BeNil())
			Expect(len(extTables)).To(Equal(1))

			errmsg := []string{}
			extTableName := db.GetQuotedSchemaTable(extTables[0].Schemaname, extTables[0].Tablename)
			q := fmt.Sprintf("SELECT errmsg FROM gp_read_error_log('%s')", extTableName)
			err = testdb.Select(&errmsg, q)
			Expect(err).To(BeNil())
			Expect(len(errmsg)).To(Equal(numPartitions))
			for _, msg := range errmsg {
				Expect(msg).To(ContainSubstring("no more data can be provided to custom formatter"))
			}
		})

		It("load key only using custom format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_custom.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = addLength(fmt.Sprintf("key%d", i))
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K string
			}{}
			err = testdb.Select(&result, "SELECT k from tbl_text_int_bigint;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load value only using custom format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_custom.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = addLength(fmt.Sprintf("value%d", i))
					// Leave keys as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V string
			}{}
			err = testdb.Select(&result, "SELECT v from tbl_text_int_bigint;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})
	})

	Describe("fixedwidth format test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_fixedwidth(k text, v1 char(4), v2 char(3), v3 char(2), p int, o bigint, t text);")

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth_gbk;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_fixedwidth_gbk(k text, v1 text, v2 text, v3 text, p int, o bigint, t text);")

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth_key_only;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_fixedwidth_key_only(k1 char(4), k2 char(3), k3 char(2), p int, o bigint, t text);")

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth_key_only_gbk;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_fixedwidth_key_only_gbk(k1 text, k2 text, k3 text, p int, o bigint, t text);")

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth_value_only;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_fixedwidth_value_only(v1 char(4), v2 char(3), v3 char(2), p int, o bigint, t text);")

			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth_value_only_gbk;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_fixedwidth_value_only_gbk(v1 text, v2 text, v3 text, p int, o bigint, t text);")

			tutil.DropHistoryTables(testdb)
			tutil.DropExternalTables(testdb)
		})

		It("load key, value with metadata using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_value_meta_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = addLength("abcdefghi\n")
					messages[i] = []byte("abcdefghi\n")
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil(), string(output))
		})

		It("load key, value with metadata GBK-encoded data using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_value_meta_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三\n"))
					key[i] = addLength(encoding_key)

					encoding_value, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n"))
					messages[i] = []byte(encoding_value)
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil(), string(output))

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})

		It("load key only using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = []byte("abcdefghi\n")
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load key only GBK-encoded data using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n"))
					key[i] = []byte(encoding_key)
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(0))
		})

		It("load multi keys using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = []byte("abcdefghi\nabcdefghi\nabcdefghi\n")
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(3 * numLines * numPartitions))
		})

		It("load multi keys GBK-encoded data using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n一二三四五六七八九\n一二三四五六七八九\n"))
					key[i] = []byte(encoding_key)
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(0))
		})

		It("load key only using fixedwidth format with error message", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines+10)
				key := make([][]byte, numLines+10)
				for i := 0; i < 500; i++ {
					key[i] = []byte("abcdefghi\n")
					// Leave messages as nil for empty value part
				}

				for i := 500; i < 510; i++ {
					key[i] = []byte("abcde\n")
					// Leave messages as nil for empty value part
				}

				for i := 510; i < 1010; i++ {
					key[i] = []byte("abcdefghi\n")
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load key only GBK-encoded data using fixedwidth format with error message", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines+10)
				key := make([][]byte, numLines+10)
				for i := 0; i < 500; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n"))
					key[i] = []byte(encoding_key)
					// Leave messages as nil for empty value part
				}

				for i := 500; i < 510; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六\n"))
					key[i] = []byte(encoding_key)
					// Leave messages as nil for empty value part
				}

				for i := 510; i < 1010; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n"))
					key[i] = []byte(encoding_key)
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only_gbk;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load multi keys using fixedwidth format with error", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = []byte("abcdefghi\nabcdef\nabcdefghi\n")
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(2 * numLines * numPartitions))
		})

		It("load multi GBK-encoded keys using fixedwidth format with error", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n一二三四五六\n一二三四五六七八九\n"))
					key[i] = []byte(encoding_key)
					// Leave messages as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_fixedwidth_key_only_gbk;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load value only using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = []byte("abcdefghi\n")
					// Leave keys as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V1 string
				V2 string
				V3 string
			}{}
			err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load value GBK-encoded data only using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					encoding_message, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n"))
					messages[i] = []byte(encoding_message)
					// Leave keys as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V1 string
				V2 string
				V3 string
			}{}
			err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only_gbk;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load values using fixedwidth format", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth_value_only;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_fixedwidth_value_only(v1 char(4),v2 char(3),v3 char(2));`)

			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = []byte("abcdefghi\nabcdefghi\nabcdefghi\n")
					// Leave keys as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V1 string
				V2 string
				V3 string
			}{}
			err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(3 * numLines * numPartitions))
		})

		It("load multi values GBK-encoded data using fixedwidth format", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, numLines)
				key := make([][]byte, numLines)
				for i := 0; i < numLines; i++ {
					encoding_message, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n一二三四五六七八九\n一二三四五六七八九\n"))
					messages[i] = []byte(encoding_message)
					// Leave keys as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V1 string
				V2 string
				V3 string
			}{}
			err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only_gbk;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(3 * numLines * numPartitions))
		})

		It("load value only using fixedwidth format with error message", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, 1010)
				key := make([][]byte, 1010)
				for i := 0; i < 500; i++ {
					messages[i] = []byte("abcdefghi\n")
					// Leave keys as nil for empty value part
				}

				for i := 500; i < 510; i++ {
					messages[i] = []byte("abcde\n")
					// Leave keys as nil for empty value part
				}

				for i := 510; i < 1010; i++ {
					messages[i] = []byte("abcdefghi\n")
					// Leave keys as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V1 string
				V2 string
				V3 string
			}{}
			err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load GBK-encoded value only using fixedwidth format with error message", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth_GBK.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)

			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([][]byte, 1010)
				key := make([][]byte, 1010)
				for i := 0; i < 500; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n"))
					messages[i] = []byte(encoding_key)
					// Leave keys as nil for empty value part
				}

				for i := 500; i < 510; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六\n"))
					messages[i] = []byte(encoding_key)
					// Leave keys as nil for empty value part
				}

				for i := 510; i < 1010; i++ {
					encoding_key, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n"))
					messages[i] = []byte(encoding_key)
					// Leave keys as nil for empty value part
				}
				testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V1 string
				V2 string
				V3 string
			}{}
			err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only_gbk;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})
	})

	It("load values using fixedwidth format with error", func() {
		configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth.yml")
		conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
		Expect(err).To(BeNil())
		config := conf.ForeignSourceKafka
		numLines := 1000
		numPartitions := 3
		source := &config.Source
		testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
		// Record the begin offset of each partition, this is not zero as the
		// same topic is reused for multiple cases.
		beginOffsets := make([]int64, numPartitions)

		for part := 0; part < numPartitions; part++ {
			// Each partition with same 1000 messages
			beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
			messages := make([][]byte, numLines)
			key := make([][]byte, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = []byte("abcdefghi\nabcdefghi123\nabcdefghi\n")
				// Leave keys as nil for empty value part
			}
			testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
				int32(part), kafka.OffsetBeginning, false)
		}

		_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).To(BeNil(), string(output))
		result := []struct {
			V1 string
			V2 string
			V3 string
		}{}
		err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(2 * numLines * numPartitions))
	})

	It("load GBK-encoded data values using fixedwidth format with error", func() {
		configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth_GBK.yml")
		conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
		Expect(err).To(BeNil())
		config := conf.ForeignSourceKafka
		numLines := 1000
		numPartitions := 3
		source := &config.Source
		testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
		// Record the begin offset of each partition, this is not zero as the
		// same topic is reused for multiple cases.
		beginOffsets := make([]int64, numPartitions)

		for part := 0; part < numPartitions; part++ {
			// Each partition with same 1000 messages
			beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
			messages := make([][]byte, numLines)
			key := make([][]byte, numLines)
			for i := 0; i < numLines; i++ {
				encoding_message, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九\n一二三四五六\n一二三四五六七八九\n"))
				messages[i] = []byte(encoding_message)
				// Leave keys as nil for empty value part
			}
			testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
				int32(part), kafka.OffsetBeginning, false)
		}

		_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).To(BeNil(), string(output))
		result := []struct {
			V1 string
			V2 string
			V3 string
		}{}
		err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only_gbk;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(2 * numLines * numPartitions))
	})

	It("load values using fixedwidth format with tasks", func() {
		testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_fixedwidth_value_only;")
		testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_fixedwidth_value_only(v1 char(4),v2 char(3),v3 char(2));`)

		configFile := testutil.GetTestDataPath("end2end_kafka_value_only_fixedwidth_with_tasks.yml")
		conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
		Expect(err).To(BeNil())
		config := conf.ForeignSourceKafka
		numLines := 1000
		numPartitions := 3
		source := &config.Source
		testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
		// Record the begin offset of each partition, this is not zero as the
		// same topic is reused for multiple cases.
		beginOffsets := make([]int64, numPartitions)

		for part := 0; part < numPartitions; part++ {
			// Each partition with same 1000 messages
			beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
			messages := make([][]byte, numLines)
			key := make([][]byte, numLines)
			for i := 0; i < numLines-1; i++ {
				messages[i] = []byte("abcdefghi\nabcdefghi\nabcdefghi\n")
				// Leave keys as nil for empty value part
			}

			messages[numLines-1] = []byte("abcdefghi\nabcdefghi123\nabcdefghi\n")
			testutil.WriteToTopicBinaryWithKey(messages, key, source.Brokers, source.Topic,
				int32(part), kafka.OffsetBeginning, false)
		}

		_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).To(BeNil(), string(output))
		result := []struct {
			V1 string
			V2 string
			V3 string
		}{}
		err = testdb.Select(&result, "SELECT v1, v2 ,v3 from tbl_fixedwidth_value_only;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(numLines*numPartitions*3 - 3 + 2))
	})

	Describe("load kafka data with server ID", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint(k text, v text, p int, o bigint, t text);")
			tutil.DropHistoryTables(testdb)
		})
		It("load kafka data by different server in parallel", func() {
			// start the second gpss on port 5100
			ctx, cancel := context.WithCancel(context.Background())
			sconfig, err := common.GetConfig("")
			Expect(err).To(BeNil())
			sconfig.ListenAddress.Port = 5100
			sconfig.Gpfdist.Port = 8090
			sconfig.ServerID = "testServerID"
			gpsscmd, _, err := testutil.StartGpssServerWithConfig(ctx, sconfig, false)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
			}()

			numPartitions := 1
			//lines per partition
			numLines := 1000

			configFile := testutil.GetTestDataPath("end2end_kafka_key_value_meta_test1.yml")
			config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
			source := &config.ForeignSourceKafka.Source
			// truncate topic test1 and get partition offset
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			testOffset := tutil.GetPartitionOffset(source.Brokers, source.Topic, 0)

			cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			jobID1 := "noServerIDJob"
			jobID2 := "testServerIDJob"
			// submit job1
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobID1)
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			// submit job2 to gpss server2
			flags = testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobID2)
			flags = testutil.WithGpssPort(flags, "5100")
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			// start job1
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID1)
			_, err = testutil.RunCliStart(cliCtx, flags)
			Expect(err).To(BeNil())
			// start job2
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID2)
			flags = testutil.WithGpssPort(flags, "5100")
			got, err := testutil.RunCliStart(cliCtx, flags)
			Expect(err).To(BeNil(), string(got))
			// write data to all partitions
			for part := 0; part < numPartitions; part++ {
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
				}
				testutil.WriteToTopic(messages, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}
			// wait for job
			serverAddr1 := fmt.Sprintf("%s:%d", "127.0.0.1", 5000)
			serverAddr2 := fmt.Sprintf("%s:%d", "127.0.0.1", sconfig.ListenAddress.Port)
			tutil.WaitForKafkaPartitionEOFByServer(jobID1, 0, testOffset+int64(numLines), serverAddr1)
			tutil.WaitForKafkaPartitionEOFByServer(jobID2, 0, testOffset+int64(numLines), serverAddr2)

			cmdarg := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
			got, err = testutil.RunCliStop(cliCtx, cmdarg)
			Expect(err).To(BeNil(), string(got))
			cmdarg = testutil.WithArgument(testutil.EmptyFlag(), jobID2)
			cmdarg = testutil.WithGpssPort(cmdarg, "5100")
			got, err = testutil.RunCliStop(cliCtx, cmdarg)
			Expect(err).To(BeNil(), string(got))
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT count(*) from tbl_text_int_bigint;")
			Expect(result[0]).To(Equal(numLines * numPartitions * 2))
		})
	})

	Describe("kafka idle action", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testutil.DropKafkaHistoryTables(testdb)
		})
		It("idle batch stop", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_idle_batch.yml")
			config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
			source := &config.ForeignSourceKafka.Source
			// truncate topic test1 and get partition offset
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			id := "testjob"

			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)
			_, err := testutil.RunCliSubmit(context.Background(), flags)
			Expect(err).To(BeNil())

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, err = testutil.RunCliStart(context.Background(), flags)
			Expect(err).To(BeNil())
			time.Sleep(time.Second * 3)
			cmdarg := testutil.WithArgument(testutil.EmptyFlag(), "--all")
			got, err := testutil.RunCliList(context.Background(), cmdarg)
			Expect(err).To(BeNil(), string(got))
			Expect(string(got)).To(MatchRegexp(id + ".*JOB_SUCCESS"))

			count := make([]int, 0)
			historyTable := config.ForeignSourceKafka.NewDefaultHistoryTableProvider().GetHistoryTable()
			err = testdb.Select(&count, "SELECT count(*) from "+historyTable)
			Expect(err).To(BeNil())
			// Job stops after idle duration expires, we should see no history records
			// due to lazy load.
			Expect(count[0]).To(Equal(0))
		})
		It("alter table during lazy init", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_idle_batch_infinite.yml")
			config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
			source := &config.ForeignSourceKafka.Source
			// truncate topic test1 and get partition offset
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			id := "testjob"

			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)
			_, err := testutil.RunCliSubmit(context.Background(), flags)
			Expect(err).To(BeNil())

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, err = testutil.RunCliStart(context.Background(), flags)
			Expect(err).To(BeNil())
			// Give the job some time to start
			time.Sleep(time.Second * 1)

			c := make(chan error)
			// Try to alter the target table
			go func() {
				_, err := testdb.Exec("ALTER TABLE tbl_1_column_text ADD COLUMN c2 int")
				c <- err
			}()

			timeout := false
			select {
			case err = <-c:
				Expect(err).To(BeNil())
			case <-time.After(time.Second * 5):
				timeout = true
			}

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, err = testutil.RunCliStop(context.Background(), flags)
			Expect(err).To(BeNil())

			Expect(timeout).To(BeFalse(), "alter table timeout")

			count := make([]int, 0)
			historyTable := config.ForeignSourceKafka.NewDefaultHistoryTableProvider().GetHistoryTable()
			err = testdb.Select(&count, "SELECT count(*) from "+historyTable)
			Expect(err).To(BeNil())
			// we should see no history records due to lazy load.
			Expect(count[0]).To(Equal(0))
		})
	})

	Describe("fallback offset test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint(k text, v text, p int, o bigint, t text);")
			tutil.DropHistoryTables(testdb)
		})

		table.DescribeTable("fallback offset if there is offset gap", func(file string) {
			configFile := testutil.GetTestDataPath(file)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			gapLines := 100
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// run gpsscli load to set history table original record
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			// write data to all partitions
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				messages := make([]string, numLines)
				key := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
				}
				testutil.WriteToTopicWithKey(messages[:gapLines], key[:gapLines], source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
				// truncate topic to make offset gap
				testutil.TruncateTopic(source.Brokers, source.Topic, []int32{int32(part)})
				testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_text_int_bigint;")
			Expect(err).To(BeNil())
			if source.FallbackOffset == kafkaconfig.FallbackEarliest {
				Expect(result[0]).To(Equal(numLines * numPartitions))
			} else {
				Expect(result[0]).To(Equal(0))
			}
		},
			table.Entry("fallback offset earliest", "end2end_kafka_fallback_earliest.yml"),
			table.Entry("fallback offset latest", "end2end_kafka_fallback_latest.yml"),
			table.Entry("fallback offset earliest v2", "end2end_kafka_fallback_earliest_v2.yml"),
			table.Entry("fallback offset latest v2", "end2end_kafka_fallback_latest_v2.yml"),
			table.Entry("fallback offset earliest consistency at_least", "end2end_kafka_fallback_earliest_at_least.yml"),
			table.Entry("fallback offset latest consistency at_least", "end2end_kafka_fallback_latest_at_least.yml"),
		)
	})

	Describe("resource leak test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint(k text, v text, p int, o bigint, t text);")
			tutil.DropHistoryTables(testdb)
		})

		It("ensure no resource leak when offset gap detected", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_offset_gap_no_fallback_v2.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			gapLines := 100
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			// run gpsscli load to set history table original record
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(HaveOccurred())

			// write data to all partitions
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				messages := make([]string, numLines)
				key := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					key[i] = fmt.Sprintf("key%d", i)
					messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
				}
				testutil.WriteToTopicWithKey(messages[:gapLines], key[:gapLines], source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
				// truncate topic to make offset gap
				testutil.TruncateTopic(source.Brokers, source.Topic, []int32{int32(part)})
				testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			// expect offset gap detected error
			Expect(err).To(HaveOccurred())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_text_int_bigint;")
			Expect(err).NotTo(HaveOccurred())
			Expect(result[0]).To(Equal(0))
		})
	})

	Describe("csv with full option", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_column;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_column(c1 int, c2 text, c3 text);")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_key_column;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_key_column(k1 text, k2 text, k3 text);")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_value_column;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_value_column(v1 text, v2 text, v3 text);")
		})

		It("load csv records with csv full option ", func() {
			records := []string{
				"id;value;note",
				"0;value1;note1",
				"1;'aaa,|'bbb';NA",
				"2;value2",
			}

			configFile := testutil.GetTestDataPath("end2end_kafka_csv_with_full_option.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.WriteToTopic(records, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, true)

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 value1 note1}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal(`{1 aaa,'bbb <nil>}`))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal(`{2 value2 <nil>}`))
		})
		It("load csv records with CR eol ", func() {
			records := []string{
				"id;value;note\r",
				"0;value1;note1\r",
				"1;'aaa,|'bbb';NA\r",
				"2;value2\r",
			}

			configFile := testutil.GetTestDataPath("end2end_kafka_csv_with_full_option.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.WriteToTopic(records, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, true)

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 value1 note1}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal(`{1 aaa,'bbb <nil>}`))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal(`{2 value2 <nil>}`))
		})
		It("load csv records with CRLF eol ", func() {
			records := []string{
				"id;value;note\r\n",
				"0;value1;note1\r\n",
				"1;'aaa,|'bbb';NA\r\n",
				"2;value2\r\n",
			}

			configFile := testutil.GetTestDataPath("end2end_kafka_csv_with_full_option.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.WriteToTopic(records, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, true)

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 value1 note1}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal(`{1 aaa,'bbb <nil>}`))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal(`{2 value2 <nil>}`))
		})
		It("load csv records with mutiple eol in one message", func() {
			records := []string{
				"id;value;note\r\n",
				"0;value1;note1\r\n0;value1;note1\r\n",  // 2 rows data
				"1;'aaa,|'bbb';NA\r\n2;'aaa,|'bbb';NA",  // 1 row data with extra data after last expected column: "3;value3;note3"
				"3;value3;note3\r\n\r\n4;value4;NA\r\n", // 1 row data with empty data line
				"5;value5;NA\n6;value6;NA\n",            // extra data after last expected column
			}

			configFile := testutil.GetTestDataPath("end2end_kafka_csv_with_full_option.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.WriteToTopic(records, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, true)

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(4))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 value1 note1}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal(`{1 aaa,'bbb <nil>}`))
			Expect(fmt.Sprintf("%v", data[3])).To(Equal(`{4 value4 <nil>}`))
		})

		It("load csv records with mutiple rows in one message", func() {
			records := []string{
				"id;value;note\r\n",
				"0;value0;note0\r\n1;value1;note1\r\n", // 2 rows data
				"2;value2;note2\r\n3;value3;note3\r\n4;value4;note4\r\n5;value5;note5\r\n6;value6;note6\r\n7;value7;note7\r\n", // 6 rows data
				"8;value8;note8\r\n9;value9;note9\r\n10;value10;note10\r\n",                                                    // 3 rows data
			}

			configFile := testutil.GetTestDataPath("end2end_kafka_csv_with_full_option.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.WriteToTopic(records, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, true)

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(11))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 value0 note0}"))
			Expect(fmt.Sprintf("%v", data[5])).To(Equal("{5 value5 note5}"))
			Expect(fmt.Sprintf("%v", data[9])).To(Equal("{9 value9 note9}"))
		})

		It("load key only csv records with Unicode", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_csv_with_encoding.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				keys := make([]string, numLines)
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					keys[i] = "一,二,三\n"
				}
				testutil.WriteToTopicWithKey(messages, keys, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				K1 string
				K2 string
				K3 string
			}{}
			err = testdb.Select(&result, "SELECT k1, k2, k3 from tbl_3_key_column;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load value only csv records with Unicode", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_csv_with_encoding.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = "四五,六七,八九\n"
				}
				testutil.WriteToTopic(messages, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil(), string(output))
			result := []struct {
				V1 string
				V2 string
				V3 string
			}{}
			err = testdb.Select(&result, "SELECT v1, v2, v3 from tbl_3_value_column;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
		})

		It("load key only csv records with mismatch encoding", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_key_only_csv_with_mismatch_encoding.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				keys := make([]string, numLines)
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					keys[i] = "一,二,三\n"
				}
				testutil.WriteToTopicWithKey(messages, keys, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil(), string(output))
		})

		It("load value only csv records with mismatch encoding", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_value_only_csv_with_mismatch_encoding.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			for part := 0; part < numPartitions; part++ {
				// Each partition with same 1000 messages
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = "四五,六七,八九\n"
				}
				testutil.WriteToTopic(messages, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}

			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil(), string(output))
		})
	})

	Describe("load kafka data with and without skip-explian", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_kafka_basic;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_basic(a int, b text);")
			tutil.DropHistoryTables(testdb)
		})
		It("load kafka data with skip-explain", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_error_config.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			jobID1 := "WithSkipExplainJob"
			// submit job1
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobID1)
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			// start job1
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID1)
			flags = testutil.WithSkipExplain(flags)
			_, err = testutil.RunCliStart(cliCtx, flags)
			Expect(err).To(BeNil())
			// wait job finished and all connections are released, in case to pass the connection leak detection
			_, _ = testutil.WaitJob(cliCtx, jobID1)
		})
		It("load kafka data without skip-explain", func() {
			configFile := testutil.GetTestDataPath("end2end_kafka_error_config.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			jobID2 := "WithoutSkipExplainJob"
			// submit job2 to gpss server2
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobID2)
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			// start job2
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID2)
			got, _ := testutil.RunCliStart(cliCtx, flags)
			Expect(string(got)).To(ContainSubstring(`start job: WithoutSkipExplainJob failed, reason: ForeignSourceKafka job failed to prepare: pq: type "ind" does not exist`))
			// wait job finished and all connections are released, in case to pass the connection leak detection
			_, _ = testutil.WaitJob(cliCtx, jobID2)
		})
	})

	Describe("execute prepare and teardown task before and after kafka job", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_kafka_task;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_task(a int, b text);")
			tutil.DropHistoryTables(testdb)
		})

		table.DescribeTable("execute prepare and teardown task with correct statement", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			config := conf.ForeignSourceKafka
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			jobID := "PrepareTeardownTask1"
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobID)
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID)
			_, err = testutil.RunCliStart(cliCtx, flags)
			Expect(err).To(BeNil())
			time.Sleep(time.Second * 1)
			_, _ = testutil.RunCliStop(context.Background(), testutil.WithAll(testutil.EmptyFlag()))
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_kafka_task")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(2))
		},
			table.Entry("correct prepare and teardown task config v2", "end2end_kafka_task_correct.yml"),
			table.Entry("correct prepare and teardown task config v3", "end2end_kafka_task_correct_v3.yml"),
		)

		table.DescribeTable("execute prepare task but not teardown task when job fail", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			_, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			jobID := "PrepareTeardownTask2"
			var flags testutil.Flager = testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, jobID)
			flags = testutil.WithSkipExplain(flags)
			flags = testutil.WithQeof(flags)
			_, err = testutil.RunCliLoad(cliCtx, flags)
			Expect(err).To(BeNil())
			time.Sleep(time.Second * 1)
			flags = testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, jobID)
			_, _ = testutil.RunCliStop(cliCtx, flags)
			_, _ = testutil.WaitJob(cliCtx, jobID)

			// Check Prepare task is executed
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_kafka_task where b='prepare_sql';")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))

			// Check Teardown task will be executed
			result1 := make([]int, 0)
			err = testdb.Select(&result1, "SELECT count(*) from tbl_kafka_task where b='teardown_sql';")
			Expect(err).To(BeNil())
			Expect(result1[0]).To(Equal(1))
		},
			table.Entry("execute prepare and job fail config v2", "end2end_kafka_task_correct_job_fail.yml"),
			table.Entry("execute prepare and job fail config v3", "end2end_kafka_task_correct_job_fail_v3.yml"),
		)

		table.DescribeTable("execute prepare task with incorrect statement", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			ctx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			var cmdarg testutil.Flager = testutil.EmptyFlag()
			jobid := "PrepareTeardownTask3"
			cmdarg = testutil.WithArgument(cmdarg, configFile)
			cmdarg = testutil.WithJobName(cmdarg, jobid)
			cmdarg = testutil.WithQeof(cmdarg)
			cmdarg = testutil.WithShow(cmdarg)
			output, err := testutil.RunCliLoad(ctx, cmdarg)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("relation \"not_exist_tbl\" does not exist"))
			cmdarg = testutil.EmptyFlag()
			cmdarg = testutil.WithArgument(cmdarg, jobid)
			_, _ = testutil.RunCliStop(ctx, cmdarg)
			_, _ = testutil.WaitJob(ctx, jobid)
		},
			table.Entry("execute incorrect prepare task config v2", "end2end_kafka_task_incorrect_prepare.yml"),
			table.Entry("execute incorrect prepare task config v3", "end2end_kafka_task_incorrect_prepare_v3.yml"),
		)
		table.DescribeTable("execute failed task and get progress", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			ctx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			// Submit job
			var flags testutil.Flager = testutil.EmptyFlag()
			jobname := "PrepareTeardownTaskAndCheckProgress"
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, jobname)
			flags = testutil.WithForce(flags)
			_, err := testutil.RunCliSubmit(ctx, flags)
			Expect(err).To(BeNil())
			// Progress without running
			flags = testutil.EmptyFlag()
			flags = testutil.WithJobName(flags, jobname)
			_, err = testutil.RunCliProgress(ctx, flags)
			Expect(err).NotTo(BeNil())
			// Start job
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobname)
			flags = testutil.WithQeof(flags)
			_, err = testutil.RunCliStart(ctx, flags)
			Expect(err).To(BeNil())
			// Progress job again
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobname)
			output, err := testutil.RunCliProgress(ctx, flags)
			Expect(err).To(BeNil())
			Expect(string(output)).To(ContainSubstring("relation \"not_exist_tbl\" does not exist"))
			flags = testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, jobname)
			_, _ = testutil.RunCliStop(ctx, flags)
			_, _ = testutil.WaitJob(ctx, jobname)
		},
			table.Entry("execute incorrect prepare task config v3", "end2end_kafka_task_incorrect_prepare_v3.yml"),
		)

		table.DescribeTable("execute teardown task with incorrect statement", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			ctx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			var cmdarg testutil.Flager = testutil.EmptyFlag()
			jobid := "PrepareTeardownTask4"
			cmdarg = testutil.WithArgument(cmdarg, configFile)
			cmdarg = testutil.WithJobName(cmdarg, jobid)
			cmdarg = testutil.WithQeof(cmdarg)
			cmdarg = testutil.WithShow(cmdarg)
			output, err := testutil.RunCliLoad(ctx, cmdarg)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("relation \"not_exist_tbl\" does not exist"))
			cmdarg = testutil.EmptyFlag()
			cmdarg = testutil.WithArgument(cmdarg, jobid)
			_, _ = testutil.RunCliStop(ctx, cmdarg)
			_, _ = testutil.WaitJob(ctx, jobid)
		},
			table.Entry("execute incorrect teardown task config v2", "end2end_kafka_task_incorrect_teardown.yml"),
			table.Entry("execute incorrect teardown task config v3", "end2end_kafka_task_incorrect_teardown_v3.yml"),
		)
	})
	Describe("test add timestamp behavior", func() {
		var dataTable string
		BeforeEach(func() {
			dataTable = "tbl_1_column_c1_c2"
			testutil.AssertQueryRuns(testdb, fmt.Sprintf("DROP TABLE IF EXISTS %s;", dataTable))
			testutil.AssertQueryRuns(testdb, fmt.Sprintf("CREATE TABLE %s(c1 int, c2 int);", dataTable))
			tutil.DropHistoryTables(testdb)
		})
		It("SAVE_FAILING_BATCH is true", func() {
			numLines := 11
			errorNum := 2
			transactions := 5
			messages := make([]string, numLines)

			configFile := testutil.GetTestDataPath("end2end_kafka_save_and_recover_timestamp_test_true.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d", i, i+1)
			}
			testutil.TruncateTopic(brokers, "test", []int32{0})
			for i := 0; i < transactions; i++ {
				testutil.WriteToTopicInTransaction(messages, brokers, "test", 0, true)
			}

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			_ = testdb.Select(&result, fmt.Sprintf("SELECT count(*) from %s;", backup))
			Expect(result[0]).To(Equal(transactions * errorNum))
			result = result[:0]
			_ = testdb.Select(&result, fmt.Sprintf("SELECT count(*) from %s;", dataTable))
			Expect(result[0]).To(Equal(transactions * (numLines - errorNum)))

			Check, err := CheckBackupColumns(backup, dataTable, true)
			Expect(err).To(BeNil())
			Expect(Check).To(Equal(true))

			configFile = testutil.GetTestDataPath("end2end_kafka_save_and_recover_timestamp_test_false.yml")
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil())
		})

		It("SAVE_FAILING_BATCH is false, and then turn to true", func() {
			numLines := 11
			errorNum := 2
			transactions := 5
			messages := make([]string, numLines)

			configFile := testutil.GetTestDataPath("end2end_kafka_save_and_recover_timestamp_test_false.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			backup := ext.GetBackupTableName(conf.ForeignSourceKafka.GetConfigKey())
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)

			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d", i, i+1)
			}
			testutil.TruncateTopic(brokers, "test", []int32{0})
			for i := 0; i < transactions; i++ {
				testutil.WriteToTopicInTransaction(messages, brokers, "test", 0, true)
			}

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			_ = testdb.Select(&result, fmt.Sprintf("SELECT count(*) from %s;", backup))
			Expect(result[0]).To(Equal(transactions * numLines))
			result = result[:0]
			_ = testdb.Select(&result, fmt.Sprintf("SELECT count(*) from %s;", dataTable))
			Expect(result[0]).To(Equal(0))

			Check, err := CheckBackupColumns(backup, dataTable, false)
			Expect(err).To(BeNil())
			Expect(Check).To(Equal(true))

			configFile = testutil.GetTestDataPath("end2end_kafka_save_and_recover_timestamp_test_true.yml")

			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d", i, i+1)
			}
			testutil.TruncateTopic(brokers, "test", []int32{0})
			for i := 0; i < transactions; i++ {
				testutil.WriteToTopicInTransaction(messages, brokers, "test", 0, true)
			}

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())

			Check, err = CheckBackupColumns(backup, dataTable, true)
			Expect(err).To(BeNil())
			Expect(Check).To(Equal(true))

			result = result[:0]
			_ = testdb.Select(&result, fmt.Sprintf("SELECT count(*) from %s;", backup))
			Expect(result[0]).To(Equal(transactions * errorNum * 2))
			result = result[:0]
			_ = testdb.Select(&result, fmt.Sprintf("SELECT count(*) from %s;", dataTable))
			Expect(result[0]).To(Equal(transactions * 2 * (numLines - errorNum)))
		})
	})

	Describe("test output with custom sql", func() {
		var (
			dataTable1      string
			dataTable2      string
			getTestDataPath = func(filename string) string {
				gpsssrc, ok := os.LookupEnv("GPSS_SRC_PATH")
				if !ok {
					panic("GPSS_SRC_PATH environment variable not set")
				}
				return path.Join(gpsssrc, "cmd/e2e/testdata", filename)
			}
		)
		BeforeEach(func() {
			dataTable1 = "tbl_1_column_c1_c2"
			dataTable2 = "tbl_2_column_c1_c2"
			testutil.AssertQueryRuns(testdb, fmt.Sprintf("DROP TABLE IF EXISTS %s;", dataTable1))
			testutil.AssertQueryRuns(testdb, fmt.Sprintf("DROP TABLE IF EXISTS %s;", dataTable2))
			testutil.AssertQueryRuns(testdb, fmt.Sprintf("CREATE TABLE %s(c1 int, c2 int);", dataTable1))
			testutil.AssertQueryRuns(testdb, fmt.Sprintf("CREATE TABLE %s(c1 int, c2 int);", dataTable2))
			tutil.DropHistoryTables(testdb)
		})

		It("custom output with no columns", func() {
			numLines := 11
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d", i, i+1)
			}
			testutil.TruncateTopic(brokers, "test", []int32{0})
			testutil.WriteToTopic(messages, brokers, "test", 0, 0, true)

			configFile := getTestDataPath("end2end_kafka_custom_output_with_no_columns.yml")
			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())

			var result []struct {
				C1 int
				C2 int
			}
			err = testdb.Select(&result, fmt.Sprintf("SELECT * from %s order by c1;", dataTable1))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(numLines))
			for i, row := range result {
				Expect(row.C1).To(Equal(i))
				Expect(row.C2).To(Equal(i + 1))
			}
		})

		It("custom output with columns", func() {
			numLines := 11
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d", i, i+1)
			}
			testutil.TruncateTopic(brokers, "test", []int32{0})
			testutil.WriteToTopic(messages, brokers, "test", 0, 0, true)

			configFile := getTestDataPath("end2end_kafka_custom_output_with_columns.yml")
			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())

			var result []struct {
				C1 int
				C2 int
			}
			err = testdb.Select(&result, fmt.Sprintf("SELECT * from %s order by c1;", dataTable1))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(numLines))
			for i, row := range result {
				Expect(row.C1).To(Equal(i + 1))
				Expect(row.C2).To(Equal(i + 2))
			}
		})

		It("custom output with multi outputs", func() {
			numLines := 11
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d", i, i+1)
			}
			testutil.TruncateTopic(brokers, "test", []int32{0})
			testutil.WriteToTopic(messages, brokers, "test", 0, 0, true)

			configFile := getTestDataPath("end2end_kafka_multi_custom_outputs.yml")
			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())

			for _, dataTable := range []string{dataTable1, dataTable2} {
				var result []struct {
					C1 int
					C2 int
				}
				err = testdb.Select(&result, fmt.Sprintf("SELECT * from %s order by c1;", dataTable))
				Expect(err).NotTo(HaveOccurred())
				Expect(len(result)).To(Equal(numLines))
				for i, row := range result {
					Expect(row.C1).To(Equal(i))
					Expect(row.C2).To(Equal(i + 1))
				}
			}
		})
	})

	table.DescribeTable("test load data with message header", func(configFileName string) {
		dataTable1 := "tbl_1_column_c1_c2_c3"
		testutil.AssertQueryRuns(testdb, fmt.Sprintf("DROP TABLE IF EXISTS %s;", dataTable1))
		testutil.AssertQueryRuns(testdb, fmt.Sprintf("CREATE TABLE %s(c1 text, c2 text, c3 text);", dataTable1))
		tutil.DropHistoryTables(testdb)
		configFile := testutil.GetTestDataPath(configFileName)
		conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
		Expect(err).To(Succeed())
		withBinaryHeaders := false
		if len(conf.ForeignSourceKafka.Input.BinaryHeaders) > 0 {
			withBinaryHeaders = true
		}

		numLines := 5
		messages := make([]string, numLines)
		headers := make([][]kafka.Header, numLines)
		for i := 0; i < numLines; i++ {
			messages[i] = fmt.Sprintf("v-%d", i)
			headers[i] = []kafka.Header{
				{
					Key:   "x-trace-id",
					Value: []byte(fmt.Sprintf("trc-%d", i)),
				},
				{
					Key:   "transaction-id",
					Value: []byte(fmt.Sprintf("txn-%d", i)),
				},
			}
		}
		testutil.TruncateTopic(brokers, "test", []int32{0})
		testutil.WriteToTopicWithHeader(messages, headers, brokers, "test", 0, 0, true)

		_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
		if err != nil {
			fmt.Println(string(output))
		}
		Expect(err).To(Succeed())

		var result []struct {
			C1 string
			C2 string
			C3 string
		}
		err = testdb.Select(&result, fmt.Sprintf("SELECT * from %s order by c1;", dataTable1))
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(numLines))
		for i, row := range result {
			Expect(row.C1).To(Equal(fmt.Sprintf("v-%d", i)))
			if withBinaryHeaders {
				s := fmt.Sprintf("trc-%d", i)
				encoded := base64.StdEncoding.EncodeToString([]byte(s))
				Expect(row.C2).To(Equal(encoded))
			} else {
				Expect(row.C2).To(Equal(fmt.Sprintf("trc-%d", i)))
			}
			Expect(row.C3).To(Equal(fmt.Sprintf("txn-%d", i)))
		}
	},
		table.Entry("message with header v2", "end2end_kafka_with_header.yml"),
		table.Entry("message with header v2 legacy consumer", "end2end_kafka_with_header_legacy_consumer.yml"),
		table.Entry("message with header v2 with binary headers", "end2end_kafka_with_header_as_binary.yml"),
		table.Entry("message with header v2 with binary headers legacy consumer", "end2end_kafka_with_header_as_binary_legacy_consumer.yml"),
	)
})

func produceBadJsonData(brokers, topic string, part int32, numLines int) {
	messages := make([]string, numLines)
	for i := 0; i < numLines; i++ {
		messages[i] = "aaaaaaaa"
	}
	testutil.WriteToTopic(messages, brokers, topic,
		part, kafka.OffsetBeginning, false)

}
func produceData(brokers, topic string, pk int, numPartitions, numLines int) int {
	for part := 0; part < numPartitions; part++ {
		// Each partition with same 1000 messages
		messages := make([]string, numLines)
		key := make([]string, numLines)
		for i := 0; i < numLines; i++ {
			key[i] = fmt.Sprintf("key%d", i)
			messages[i] = fmt.Sprintf(`{"pk": %d, "data": "%d"}`, pk, i)
			pk++
		}

		// Cause the expression "(value->>'data')::int" to fail
		// Only write bad expression to partition 0
		if part == 0 {
			messages[0] = `{"data": "aaa"}`
		}

		testutil.WriteToTopicWithKey(messages, key, brokers, topic,
			int32(part), kafka.OffsetBeginning, false)
	}
	return pk
}

func produceNormalData(brokers, topic string, pk int, numPartitions, numLines int) int {
	for part := 0; part < numPartitions; part++ {
		messages := make([]string, numLines)
		key := make([]string, numLines)
		for i := 0; i < numLines; i++ {
			key[i] = fmt.Sprintf("key%d", i)
			messages[i] = fmt.Sprintf(`{"pk": %d, "data": "%d"}`, pk, i)
			pk++
		}

		testutil.WriteToTopicWithKey(messages, key, brokers, topic,
			int32(part), kafka.OffsetBeginning, false)
	}
	return pk
}

func checkCommittedOffset(c1, c2 []kafka.TopicPartition, count int) {
	Expect(len(c1)).To(Equal(len(c2)))
	if len(c1) == 0 {
		return
	}
	sum := 0
	for _, tp := range c1 {
		for _, tp2 := range c2 {
			if tp2.Partition == tp.Partition {
				sum += int(tp2.Offset - tp.Offset)
				break
			}
		}
	}
	Expect(sum).To(Equal(count))
}

// Add 4 bytes length before the string. This format is used by gpformatter.
func addLength(msg string) []byte {
	l := []byte{0, 0, 0, 0}
	binary.LittleEndian.PutUint32(l, uint32(len(msg)))
	return append(l, []byte(msg)...)
}

func CheckBackupColumns(backup, dataTable string, isRecover bool) (res bool, err error) {

	columns, err := testdb.DescribeTable("public", backup)
	if err != nil {
		return false, err
	}
	backupColumns := make([]string, 0, len(columns))
	for _, col := range columns {
		backupColumns = append(backupColumns, col.Name())
	}

	columns, err = testdb.DescribeTable("public", dataTable)
	if err != nil {
		return false, err
	}

	dataColumns := make(map[string]struct{})
	for _, col := range columns {
		dataColumns[col.Name()] = struct{}{}
	}
	res = true
	dataColumns[ext.TimestampColumn] = struct{}{}
	if isRecover {
		dataColumns[ext.ExpressionErrorColumn] = struct{}{}
	}

	for _, col := range backupColumns {
		_, ok := dataColumns[col]
		res = res && ok
	}

	res = res && (len(backupColumns) == len(dataColumns))

	return res, nil
}
