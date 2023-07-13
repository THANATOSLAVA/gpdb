package kafkaload_test

import (
	"context"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/parse"
)

var _ = Describe("kafka load with filtered outputs", func() {
	Describe("filter outputs test cases", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_int_bigint;")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_int_bigint(pk int, data int, key text, p int, o bigint);")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_bigint(pk int, key text, p int, o bigint);")
			testutil.DropKafkaHistoryTables(testdb)
		})

		table.DescribeTable("load data into gpdb with single output filter", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			produceNormalData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var count []int
			// check target table
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(1500))
		},
			table.Entry("single output with filter config v2", "end2end_kafka_output_filter_v2.yml"),
			table.Entry("single output with filter config v3", "end2end_kafka_output_filter_v3.yml"),
		)

		table.DescribeTable("load data into gpdb with input filter and single output filter", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			produceNormalData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var count []int
			// check target table
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(500))
		},
			table.Entry("single output with input filter and single output filter config v2", "end2end_kafka_input_output_filter_v2.yml"),
			table.Entry("single output with input filter and single output filter config v3", "end2end_kafka_input_output_filter_v3.yml"),
		)

		table.DescribeTable("load data into gpdb with multiple outputs filter", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			produceNormalData(source.Brokers, source.Topic, 0, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var count []int
			// check target table 1
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(1000))

			// check target table 2
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(500))
		},
			table.Entry("multiple outputs with filter config v2", "end2end_kafka_multiple_outputs_filter_v2.yml"),
			table.Entry("multiple outputs with filter config v3", "end2end_kafka_multiple_outputs_filter_v3.yml"),
		)

	})
})
