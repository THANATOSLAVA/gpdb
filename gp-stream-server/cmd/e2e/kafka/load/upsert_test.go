package kafkaload_test

import (
	"context"
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/parse"
)

var _ = Describe("kafka load in fast mode", func() {
	Describe("fast mode test cases", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_key;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_key(c1 int primary key , c2 int, c3 text);")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_combined_key;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_combined_key(c1 int, c2 int, c3 text, primary key(c1, c2));")
			testutil.DropKafkaHistoryTables(testdb)
		})

		table.DescribeTable("delete+insert/upsert with signal primary/unique key", func(filename string) {
			// These cases will run at fast mode (DELETE+INSERT) in gpdb6,
			// at fast mode with upsert (UPSERT) in gpdb7, respectively.
			// The result must be the same.
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			repNumLines := 3
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			pk := 0
			for part := 0; part < numPartitions; part++ {
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = fmt.Sprintf("%d,%d,%s", pk, i, "text")
					pk++
				}
				testutil.WriteToTopic(messages, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}
			// add additional 3 lines with same primary/unique key to trigger UPSERT/DELETE+INSERT test
			pk = 0
			messages := make([]string, repNumLines)
			for i := 0; i < repNumLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d,%s", pk, i, "text")
				pk++
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(0), kafka.OffsetBeginning, false)

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var count []int
			// check target table
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_with_key;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * numPartitions))
		},
			table.Entry("delete+insert/upsert with single unique key", "end2end_kafka_upsert_single_key_v2.yml"),
			table.Entry("delete+insert/upsert with single unique key", "end2end_kafka_upsert_single_key_v3.yml"),
		)

		table.DescribeTable("delete+insert/upsert with combined primary/unique key", func(filename string) {
			// These cases will run at fast mode (DELETE+INSERT) in gpdb6,
			// at fast mode with upsert (UPSERT) in gpdb7, respectively.
			// The result must be the same.
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			repNumLines := 3
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			// Record the begin offset of each partition, this is not zero as the
			// same topic is reused for multiple cases.
			beginOffsets := make([]int64, numPartitions)
			pk := 0
			for part := 0; part < numPartitions; part++ {
				beginOffsets[part] = testutil.GetPartitionOffset(source.Brokers, source.Topic, int32(part))
				messages := make([]string, numLines)
				for i := 0; i < numLines; i++ {
					messages[i] = fmt.Sprintf("%d,%d,%s", pk, i, "text")
					pk++
				}
				testutil.WriteToTopic(messages, source.Brokers, source.Topic,
					int32(part), kafka.OffsetBeginning, false)
			}
			// add additional 3 lines with same primary/unique key to trigger UPSERT/DELETE+INSERT test
			pk = 0
			messages := make([]string, repNumLines)
			for i := 0; i < repNumLines; i++ {
				messages[i] = fmt.Sprintf("%d,%d,%s", pk, i, "text")
				pk++
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(0), kafka.OffsetBeginning, false)

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var count []int
			// check target table
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_with_combined_key;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * numPartitions))
		},
			table.Entry("delete+insert/upsert with combined unique key", "end2end_kafka_upsert_combined_key_v2.yml"),
			table.Entry("delete+insert/upsert with combined unique key", "end2end_kafka_upsert_combined_key_v3.yml"),
		)

	})
})
