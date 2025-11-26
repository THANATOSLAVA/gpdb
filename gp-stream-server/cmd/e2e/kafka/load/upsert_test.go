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

		table.DescribeTable("delete+insert/upsert with single primary/unique key", func(filename string) {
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
			table.Entry("delete+insert/upsert with combined unique key", "end2end_kafka_upsert_combined_pkey_merge_single_key_v2.yml"),
			table.Entry("delete+insert/upsert with combined unique key", "end2end_kafka_upsert_combined_pkey_merge_single_key_v3.yml"),
		)

		table.DescribeTable("upsert all columns with delete condition", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			lines := 1000
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			messages := make([]string, lines)
			for i := 0; i < lines; i++ {
				messages[i] = fmt.Sprintf("%d,%d,%s", i, i+1, fmt.Sprintf("text-%d", i))
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(0), kafka.OffsetBeginning, true)

			testutil.AssertQueryRuns(testdb, "insert into tbl_with_key values(1,1,'t'),(2,2,'p');")

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int64
				C2 int64
				C3 string
			}
			err = testdb.Select(&result, "SELECT c1,c2,c3 from tbl_with_key order by c1;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(lines - 1))
			for _, r := range result {
				// c2==2 should be deleted
				Expect(r.C2).NotTo(Equal(int64(2)))
				Expect(r.C2).To(Equal(r.C1 + 1))
				Expect(r.C3).To(Equal(fmt.Sprintf("text-%d", r.C1)))
			}
		},
			table.Entry("upsert all columns with delete condition v2", "end2end_kafka_upsert_all_columns_with_delete_condition_v2.yml"),
			table.Entry("upsert all columns with delete condition v3", "end2end_kafka_upsert_all_columns_with_delete_condition_v3.yml"),
		)

		table.DescribeTable("upsert partial columns with delete condition", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			lines := 1000
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			messages := make([]string, lines)
			for i := 0; i < lines; i++ {
				messages[i] = fmt.Sprintf("%d,%d,%s", i, i+1, fmt.Sprintf("text-%d", i))
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(0), kafka.OffsetBeginning, true)

			testutil.AssertQueryRuns(testdb, "insert into tbl_with_key values(0,2,'t'),(2,13,'x');")

			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int64
				C2 int64
				C3 string
			}
			err = testdb.Select(&result, "SELECT c1,c2,c3 from tbl_with_key order by c1;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(lines - 1))
			for _, r := range result {
				// (1,2,'text-1') should be deleted
				Expect(r.C1).NotTo(Equal(int64(1)))
				switch r.C1 {
				// for (0,2,'t'),(2,13,'x'), c2 is not updated, (0,2,'t') should not be deleted
				case 0:
					Expect(r.C2).To(Equal(int64(2)))
				case 2:
					Expect(r.C2).To(Equal(int64(13)))
				default:
					Expect(r.C2).To(Equal(r.C1 + 1))
				}
				// all c3 columns should be updated
				Expect(r.C3).To(Equal(fmt.Sprintf("text-%d", r.C1)))
			}
		},
			table.Entry("upsert partial columns with delete condition v2", "end2end_kafka_upsert_partial_columns_with_delete_condition_v2.yml"),
			table.Entry("upsert partial columns with delete condition v3", "end2end_kafka_upsert_partial_columns_with_delete_condition_v3.yml"),
		)
	})
})
