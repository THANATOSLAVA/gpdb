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
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	loader           testutil.JobLoader
	gpsscmd          *exec.Cmd
	testdb           db.GPDBConnection
	brokers          = "127.0.0.1:9092"
)

func TestLoad(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Load Suite")
}

const gpformatterUDF = `CREATE OR REPLACE FUNCTION formatter_in() RETURNS record
AS '$libdir/gpformatter.so', 'formatter_import'
LANGUAGE C STABLE;`

var _ = BeforeSuite(func() {
	testutil.CreateTopic("test1", 1, brokers)
	testutil.CreateTopic("test3", 3, brokers)
	testdb = testutil.OpenTestDbConnection()
	var err error
	gpsscmd, err = testutil.StartDefaultGpssServerNoOutput(totalCtx, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())

	testutil.AssertQueryRuns(testdb, gpformatterUDF)
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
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

var _ = Describe("kafka schedule end to end integration tests", func() {
	Describe("kafka schedule quit-at-eof", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testutil.DropKafkaHistoryTables(testdb)
		})
		table.DescribeTable("kafka schedule quit-at-eof", func(filename string) {
			var gpsscliPath = "../../../../gpsscli"
			now := time.Now()
			d, _ := time.ParseDuration("1s")
			timeStr := "time=" + now.Add(d).Format("15:04:05")
			configFile := testutil.GetTestDataPath(filename)
			command := exec.Command(gpsscliPath, "load", configFile, "--property", timeStr)
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("job"))
			time.Sleep(time.Second * 2)
			cmdarg := testutil.WithArgument(testutil.EmptyFlag(), "--all")
			got, err := testutil.RunCliList(context.Background(), cmdarg)
			Expect(err).To(BeNil(), string(got))
			Expect(string(got)).To(MatchRegexp("end2end_kafka_eof.*JOB_SUCCESS"))
		},
			table.Entry("kafka schedule quit-at-eof config v2", "end2end_kafka_eof_v2.yml"),
			table.Entry("kafka schedule quit-at-eof config v3", "end2end_kafka_eof_v3.yml"),
		)
	})

	Describe("kafka schedule stop", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testutil.DropKafkaHistoryTables(testdb)
		})
		table.DescribeTable("kafka schedule stop", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.Kafka.Source
			// truncate topic test1 and get partition offset
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			id := "scheduletest"

			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)

			_, err := testutil.RunCliSubmit(context.Background(), flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, err = testutil.RunCliStart(context.Background(), flags)
			Expect(err).To(BeNil())
			time.Sleep(time.Second * 5)
			cmdarg := testutil.WithArgument(testutil.EmptyFlag(), "--all")
			got, err := testutil.RunCliList(context.Background(), cmdarg)
			Expect(err).To(BeNil(), string(got))
			Expect(string(got)).To(MatchRegexp(id + ".*JOB_STOPPED"))
		},
			table.Entry("kafka schedule stop config v2", "end2end_kafka_alive_v2.yml"),
			table.Entry("kafka schedule stop config v3", "end2end_kafka_alive_v3.yml"),
		)
	})

	Describe("kafka schedule stop and restart", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testutil.DropKafkaHistoryTables(testdb)
		})
		table.DescribeTable("kafka schedule stop restart", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.Kafka.Source
			// truncate topic test1 and get partition offset
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			id := "scheduletest"

			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)

			_, err := testutil.RunCliSubmit(context.Background(), flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, err = testutil.RunCliStart(context.Background(), flags)
			Expect(err).To(BeNil())
			time.Sleep(time.Second * 10)
			cmdarg := testutil.WithArgument(testutil.EmptyFlag(), "--all")
			got, err := testutil.RunCliList(context.Background(), cmdarg)
			Expect(err).To(BeNil(), string(got))
			Expect(string(got)).To(MatchRegexp(id + ".*JOB_STOPPED"))
		},
			table.Entry("kafka schedule stop and restart config v2", "end2end_kafka_alive_restart_v2.yml"),
			table.Entry("kafka schedule stop and restart config v3", "end2end_kafka_alive_restart_v3.yml"),
		)
	})

})
