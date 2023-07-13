package kafkaload_test

import (
	"context"
	"fmt"
	"regexp"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
)

var _ = Describe("kafka load with multiple outputs", func() {
	Describe("multiple outputs test cases", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_int_bigint;")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_bigint;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_int_bigint(pk int, data int, key text, p int, o bigint);")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_bigint(pk int, key text, p int, o bigint);")
			testutil.DropKafkaHistoryTables(testdb)
		})
		table.DescribeTable("load valid json data into multiple outputs", func(filename string) {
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
			Expect(count[0]).To(Equal(numLines * numPartitions))

			// check target table 2
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * numPartitions))
		},
			table.Entry("multiple outputs config v2", "end2end_kafka_multiple_outputs_v2.yml"),
			table.Entry("multiple oututs config v3", "end2end_kafka_multiple_outputs_v3.yml"),
		)

		table.DescribeTable("load valid json data with stop occurred", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

			produceNormalData(source.Brokers, source.Topic, 0, numPartitions, numLines)

			var cmdarg testutil.Flager = testutil.EmptyFlag()
			ctx := context.Background()
			jobid := testutil.NewJobID()
			cmdarg = testutil.WithArgument(cmdarg, configFile)
			cmdarg = testutil.WithJobName(cmdarg, jobid)

			_, err = testutil.RunCliSubmit(ctx, cmdarg)
			Expect(err).To(BeNil())

			cmdarg1 := testutil.WithArgument(testutil.EmptyFlag(), jobid)
			_, err = testutil.RunCliStart(ctx, cmdarg1)
			Expect(err).To(BeNil())

			flags := testutil.WithArgument(testutil.EmptyFlag(), jobid)
			_, err = testutil.RunCliStop(context.Background(), flags)
			Expect(err).To(BeNil())
		},
			table.Entry("multiple outputs config v3", "end2end_kafka_multiple_outputs_v3.yml"),
		)

		table.DescribeTable("json data into multiple outputs with error limit", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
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
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(0))
		},
			table.Entry("multiple outputs config v2 with error limit", "end2end_kafka_multiple_outputs_error_limit_v2.yml"),
			table.Entry("multiple outputs config v3 with error limit", "end2end_kafka_multiple_outputs_error_limit_v3.yml"),
		)

		table.DescribeTable("kafka offsets are not aligned on starting", func(filename string) {
			sFileName := fmt.Sprintf("single_output_%s", filename)
			configFile := testutil.GetTestDataPath(sFileName)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			config := conf.ForeignSourceKafka
			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			pk := produceNormalData(source.Brokers, source.Topic, 0, numPartitions, numLines)

			// load data to single target table
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var count []int
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * numPartitions))

			configFile = testutil.GetTestDataPath(filename)
			produceNormalData(source.Brokers, source.Topic, pk, numPartitions, numLines)
			// load data to multiple target tables
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			// target table 1 has good data
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * numPartitions * 2))

			// target table 2 doesn't use invalid 'data' field in json, so it has all data except bad2
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * numPartitions * 2))
		},
			table.Entry("multiple outputs config v2 with non-aligned offsets", "end2end_kafka_multiple_outputs_non_aligned_v2.yml"),
			table.Entry("multiple outputs config v3 with non-aligned offsets", "end2end_kafka_multiple_outputs_non_aligned_v3.yml"),
		)

		table.DescribeTable("kafka offsets are not aligned on starting, with expression error and recovery", func(filename string) {
			sFileName := fmt.Sprintf("single_output_%s", filename)
			configFile := testutil.GetTestDataPath(sFileName)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			dropBackupTables(config)

			numLines := 1000
			numPartitions := 3
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			pk := produceData(source.Brokers, source.Topic, 0, numPartitions, numLines)

			// load data to single target table
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			bad := 1
			good := numLines*numPartitions - bad
			var count []int
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))

			configFile = testutil.GetTestDataPath(filename)
			produceData(source.Brokers, source.Topic, pk, numPartitions, numLines)
			// load data to multiple target tables
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			// target table 1 has good data
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good * 2))

			// target table 2 doesn't use invalid 'data' field in json, so it has all data
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * numPartitions * 2))
		},
			table.Entry("multiple outputs config v2 with non-aligned offsets and backup", "end2end_kafka_multiple_outputs_non_aligned_backup_v2.yml"),
			table.Entry("multiple outputs config v2 with non-aligned offsets and backup, insert mode", "end2end_kafka_multiple_outputs_non_aligned_backup_insert_v2.yml"),
			table.Entry("multiple outputs config v3 with non-aligned offsets and backup", "end2end_kafka_multiple_outputs_non_aligned_backup_v3.yml"),
			table.Entry("multiple outputs config v3 with non-aligned offsets and backup, insert mode", "end2end_kafka_multiple_outputs_non_aligned_backup_insert_v3.yml"),
		)

		table.DescribeTable("good json data with expression error, redirect to backup table", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			backupTables := dropBackupTables(config)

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

			for _, backup := range backupTables {
				count = count[:0]
				err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
				Expect(err).To(BeNil())
				Expect(count[0]).To(Equal(bad))
			}
			// Produce some data and load again, should reuse backup table
			produceData(source.Brokers, source.Topic, pk, numPartitions, numLines)
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			// target table 1 has twice good data
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good * 2))

			// backup table has twice bad data
			for _, backup := range backupTables {
				count = count[:0]
				err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
				Expect(err).To(BeNil())
				Expect(count[0]).To(Equal(bad * 2))
			}

			// target table 2 has twice good data
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good * 2))
		},
			table.Entry("multiple outputs config v2 with backup & restore", "end2end_kafka_multiple_outputs_error_redirect_v2.yml"),
			table.Entry("multiple outputs config v3 with backup & restore", "end2end_kafka_multiple_outputs_error_redirect_v3.yml"),
		)

		table.DescribeTable("multiple outputs within error limit, has expression error, redirect and then auto recovery", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			config := conf.ForeignSourceKafka
			backupTables := dropBackupTables(config)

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
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))

			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(good))

			version, err := testdb.GetGPDBVersion()
			Expect(err).To(BeNil())
			for _, backup := range backupTables {
				if version.Major >= 6 {
					var msg []string
					err = testdb.Select(&msg, fmt.Sprintf("SELECT gpss_expression_error from %s;", backup))
					Expect(err).To(BeNil())
					Expect(len(msg)).To(Equal(bad))
					expr := "invalid input syntax for .*integer: \"aaa\""
					ok := regexp.MustCompile(expr).Match([]byte(msg[0]))
					Expect(ok).To(BeTrue())
				} else {
					count = count[:0]
					err = testdb.Select(&count, fmt.Sprintf("SELECT count(*) from %s;", backup))
					Expect(err).To(BeNil())
					Expect(count[0]).To(Equal(bad))
				}
			}
			committed2 := testutil.GetCommitted(source.Brokers, "gpsse2e", source.Topic, []int32{0, 1, 2})
			checkCommittedOffset(committed, committed2, numLines*numPartitions*2+numBadLines)
		},
			table.Entry("config v2 with auto recovery", "end2end_kafka_multiple_outputs_error_redirect_recovery_v2.yml"),
			table.Entry("config v3 with auto recovery", "end2end_kafka_multiple_outputs_error_redirect_recovery_v3.yml"),
		)

		table.DescribeTable("load partial partitions of kafka separately", func(file string) {
			configFile := testutil.GetTestDataPath(file)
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

			parts := config.Source.GetPartitions()
			var count []int
			// check target table 1
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * len(parts)))

			// check target table 2
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_int_bigint;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(numLines * len(parts)))
		},
			table.Entry("load partition range for multiple outputs", "end2end_kafka_multiple_outputs_partial_load_range.yml"),
			table.Entry("load partition range for multiple outputs v3", "end2end_kafka_multiple_outputs_partial_load_range_v3.yml"),
		)
	})
})

// dropBackupTables drop backup tables if exist and return the table name
func dropBackupTables(config *kafkaconfig.ForeignSourceJobConfig) []string {
	backupTables := make([]string, 0)
	keys := config.GetConfigKeys()
	for _, key := range keys {
		backup := ext.GetBackupTableName(key)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS "+backup)
		backupTables = append(backupTables, backup)
	}
	return backupTables
}
