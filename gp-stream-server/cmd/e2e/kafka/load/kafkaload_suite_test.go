package kafkaload_test

import (
	"context"
	"fmt"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	loader           testutil.JobLoader
	gpsscmd          *exec.Cmd
	output           <-chan string
	testdb           db.GPDBConnection
)

func TestLoad(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Load Suite")
}

var _ = BeforeSuite(func() {
	testutil.CreateTopic("test3", 3, "127.0.0.1:9092")

	testdb = testutil.OpenTestDbConnection()
	var err error
	gpsscmd, output, err = testutil.StartDefaultGpssServer(totalCtx, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
	// Wait for gpss to close stdout pipe
	for range output {
	}
	endAll()
})

var _ = BeforeEach(func() {
	var err error
	loader, err = testutil.GetLoader()
	Expect(err).NotTo(HaveOccurred())
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

var _ = Describe("kafkload end to end integration tests", func() {
	Describe("metadata test", func() {
		It("load value with metadata", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_int_bigint(k text, v text, p int, o bigint, t text);")
			configFile := testutil.GetTestDataPath("end2end_kafka_key_value_meta.yml")
			conf, err := parse.OmniParseFileToJobConfig(configFile)
			Expect(err).To(BeNil())
			config := conf.Kafka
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

			_, err = testutil.GpsscliLoad(context.Background(), configFile)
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
			conf, err := parse.OmniParseFileToJobConfig(configFile)
			Expect(err).To(BeNil())
			config := conf.Kafka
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
			_, err = testutil.GpsscliLoad(context.Background(), configFile)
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
	})
})
