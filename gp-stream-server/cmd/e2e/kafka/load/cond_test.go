package kafkaload_test

import (
	"context"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("kafka load with delete condition", func() {
	Describe("kafka job with delete condition test cases", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_columns;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testutil.AssertQueryRuns(testdb, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 1),(2, 'bb', 1);")
			testutil.DropKafkaHistoryTables(testdb)
		})

		table.DescribeTable("kafka job with single delete condition test cases", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config := utils.ParseConfigForTest(configFile)
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})

			message := "1,aa,0"
			utils.KafkaWriteMessages([]string{message}, config)

			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			var count []int
			// check target table
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_3_columns;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(1))
		},
			table.Entry("kafka job with single delete condition test case v2", "simple_correct_delete_condition_v2.yml"),
			table.Entry("kafka job with single delete condition test case v3", "simple_correct_delete_condition_v3.yml"),
		)
	})

	Describe("cdc demo with update and delete condition test case", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_cdc;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_cdc(c1 int PRIMARY KEY, c2 text);")
			testutil.AssertQueryRuns(testdb, "INSERT INTO tbl_cdc VALUES(1, 'aa'),(2, 'bb');")
			testutil.DropKafkaHistoryTables(testdb)
		})

		table.DescribeTable("cdc demo with update and delete condition", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config := utils.ParseConfigForTest(configFile)
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})

			messages := make([]string, 3)
			key := make([]string, 3)
			// insert operation
			key[0] = "key0"
			messages[0] = "public.tbl_cdc,i,C04CA03,c1,integer,3,c2,text,cc"
			// update operation
			key[1] = "key1"
			messages[1] = "public.tbl_cdc,u,C04CA04,c1,integer,2,c2,text,ee"
			// delete operation
			key[2] = "key2"
			messages[2] = "public.tbl_cdc,d,C04CA05,c1,integer,1,c2,text,aa"

			testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, false)

			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			// check update result
			var result []string
			result = result[:0]
			err = testdb.Select(&result, "SELECT c2 FROM tbl_cdc where c1=2;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal("ee"))
			// check delete result
			var count []int
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_cdc;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(2))
		},
			table.Entry("cdc demo with update and delete condition v3", "cdc_demo_v3.yml"),
			table.Entry("cdc demo with update and delete condition v2", "cdc_demo_v2.yml"),
		)
	})

	Describe("cdc demo with update and delete condition test case, test reader_poll_size=1", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_cdc;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_cdc(c1 int PRIMARY KEY, c2 text);")
			testutil.DropKafkaHistoryTables(testdb)
		})

		table.DescribeTable("cdc demo with update and delete condition, test reader_poll_size=1", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config := utils.ParseConfigForTest(configFile)
			source := &config.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})

			messages := make([]string, 5)
			key := make([]string, 5)
			// insert operation
			key[0] = "key0"
			messages[0] = "public.tbl_cdc,i,C04CA01,c1,integer,1,c2,text,aa"
			key[1] = "key1"
			messages[1] = "public.tbl_cdc,i,C04CA02,c1,integer,2,c2,text,bb"
			key[2] = "key2"
			messages[2] = "public.tbl_cdc,i,C04CA03,c1,integer,3,c2,text,cc"
			// update operation
			key[3] = "key3"
			messages[3] = "public.tbl_cdc,u,C04CA04,c1,integer,2,c2,text,ee"
			// delete operation
			// pay attention: we wanna delete key0 data in key4
			key[4] = "key4"
			messages[4] = "public.tbl_cdc,d,C04CA05,c1,integer,1,c2,text,aa"

			testutil.WriteToTopicWithKey(messages, key, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, false)

			_, _, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())
			// Check update result
			var result []string
			result = result[:0]
			err = testdb.Select(&result, "SELECT c2 FROM tbl_cdc where c1=2;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal("ee"))
			/* Check delete result
			 * if reader_poll_size = 200, all the 5 data will combine into a batch,
			 * then delete operation of key4 will fail.
			 * This test case is mainly for testing reader_poll_size=1
			 */
			var count []int
			count = count[:0]
			err = testdb.Select(&count, "SELECT count(*) from tbl_cdc;")
			Expect(err).To(BeNil())
			Expect(count[0]).To(Equal(2))
		},
			table.Entry("cdc demo with update and delete condition v3", "cdc_demo_v3.yml"),
			table.Entry("cdc demo with update and delete condition v2", "cdc_demo_v2.yml"),
		)
	})

})
