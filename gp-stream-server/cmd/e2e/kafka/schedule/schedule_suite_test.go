package kafkaload_test

import (
	"context"
	"fmt"
	"log"
	"os"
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

// Check that an application name in pg_stat_activity exists matching to the expected name
func checkApplicationName(expectedAppName string) {
	result := make([]int, 0)
	err := testdb.Select(&result, "SELECT count(*) FROM pg_stat_activity WHERE application_name=$1", expectedAppName)
	Expect(err).To(BeNil())
	Expect(result).NotTo(Equal(0))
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
	testdb.Close()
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
			testutil.TruncateTopic("localhost:9092", "test1", []int32{0})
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
			source := &config.ForeignSourceKafka.Source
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
			checkApplicationName(id)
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
			source := &config.ForeignSourceKafka.Source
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

	Describe("kafka schedule infinite restart", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testutil.DropKafkaHistoryTables(testdb)
		})
		table.DescribeTable("kafka schedule infinite restart", func(filename string) {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_my_counter(name text, value bigint);")
			testutil.AssertQueryRuns(testdb, "INSERT INTO tbl_my_counter VALUES('retry',0);")
			defer testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_my_counter;")

			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.ForeignSourceKafka.Source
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
			time.Sleep(time.Second * 2)
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT value from tbl_my_counter where name='retry';")
			restarts := result[0]
			time.Sleep(time.Second * 3)
			_ = testdb.Select(&result, "SELECT value from tbl_my_counter where name='retry';")
			Expect(result[0]).ToNot(Equal(restarts))

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			// No need to check the returned error, because stop may fail if job is stopped
			_, _ = testutil.RunCliStop(context.Background(), flags)
			// Todo: check the reason of alert test cases failure if we remove the job
			//testutil.RunCliRemove(context.Background(), flags)
		},
			table.Entry("kafka schedule infinite restart config v3", "end2end_kafka_alive_restart_inf_v3.yml"),
		)
	})

	Describe("alert if job stops", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text2;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text2(c1 TEXT);")
			testutil.DropKafkaHistoryTables(testdb)
			f, err := os.Create("/home/gpadmin/alert_test.sh")
			Expect(err).To(BeNil())
			str := `#! /bin/bash
echo $GPSSJOB_NAME becomes $GPSSJOB_STATUS because $GPSSJOB_DETAIL  >> /home/gpadmin/output.txt`
			_, err = f.WriteString(str)
			Expect(err).To(BeNil())
			err = f.Chmod(0777)
			Expect(err).To(BeNil())
			err = f.Close()
			Expect(err).To(BeNil())
		})

		AfterEach(func() {
			err := os.Remove("/home/gpadmin/alert_test.sh")
			Expect(err).To(BeNil())
			err = os.Remove("/home/gpadmin/output.txt")
			Expect(err).To(BeNil())
		})

		table.DescribeTable("alert if job stops, simple demo", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.ForeignSourceKafka.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			id := "scheduletest"

			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)

			output, err := testutil.RunCliSubmit(context.Background(), flags)
			Expect(err).To(BeNil(), string(output))
			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			output, err = testutil.RunCliStart(context.Background(), flags)
			Expect(err).To(BeNil(), string(output))
			time.Sleep(time.Second * 20)

			content, err := os.ReadFile("/home/gpadmin/output.txt")
			if err != nil {
				fmt.Println(err)
			}
			strContent := string(content)
			// only repeate 3 times
			Expect(string(strContent)).To(ContainSubstring(("scheduletest becomes JobStatusStopped because stop by user or schedule\nscheduletest becomes JobStatusStopped because stop by user or schedule\nscheduletest becomes JobStatusStopped because stop by user or schedule")))
			// if 4 times, not fit
			Expect(string(strContent)).NotTo(ContainSubstring(("scheduletest becomes JobStatusStopped because stop by user or schedule\nscheduletest becomes JobStatusStopped because stop by user or schedule\nscheduletest becomes JobStatusStopped because stop by user or schedule\nscheduletest becomes JobStatusStopped because stop by user or schedule")))
		},
			table.Entry("alert if job stops, simple demo, config v2", "end2end_kafka_alert_v2.yml"),
			table.Entry("alert if job stops, simple demo, config v3", "end2end_kafka_alert_v3.yml"),
		)

		table.DescribeTable("alert if job stops with workdir, command is ./alert_test.sh", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.ForeignSourceKafka.Source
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

			content, err := os.ReadFile("/home/gpadmin/output.txt")
			if err != nil {
				fmt.Println(err)
			}
			strContent := string(content)
			Expect(string(strContent)).To(ContainSubstring(("scheduletest becomes JobStatusStopped because stop by user or schedule")))
		},
			table.Entry("alert if job stops with workdir, command is ./alert_test.sh", "end2end_kafka_alert_with_workdir_v3.yml"),
		)

		table.DescribeTable("alert if job stops without workdir, command is /home/gpadmin/alert_test.sh", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.ForeignSourceKafka.Source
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

			content, err := os.ReadFile("/home/gpadmin/output.txt")
			if err != nil {
				fmt.Println(err)
			}
			strContent := string(content)
			Expect(string(strContent)).To(ContainSubstring(("scheduletest becomes JobStatusStopped because stop by user or schedule")))
		},
			table.Entry("alert if job stops without workdir, command is /home/gpadmin/alert_test.sh", "end2end_kafka_alert_without_workdir_v3.yml"),
		)

		// Job'alert' and Job'alert2' will alert when job stops according to their own environment variables.
		// TODO: This case is very flaky, in order to release successfully, we just skip it. We will re-analyze this in the future.
		table.PDescribeTable("alert if job stops, two jobs at the same time", func(filename string) {
			f2, err := os.Create("/home/gpadmin/alert_test2.sh")
			Expect(err).To(BeNil())
			str2 := `#! /bin/bash
echo $GPSSJOB_NAME becomes $GPSSJOB_STATUS because $GPSSJOB_DETAIL  >> /home/gpadmin/output2.txt`
			_, err = f2.WriteString(str2)
			Expect(err).To(BeNil())
			err = f2.Chmod(0777)
			Expect(err).To(BeNil())
			err = f2.Close()
			Expect(err).To(BeNil())

			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.ForeignSourceKafka.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			id := "alert"

			configFile2 := testutil.GetTestDataPath("end2end_kafka_alert2_v3.yml")
			config2, err2 := parse.OmniParseFileToJobConfig(configFile2, nil)
			Expect(err2).To(BeNil())
			source2 := &config2.ForeignSourceKafka.Source
			testutil.TruncateTopic(source2.Brokers, source2.Topic, []int32{0})
			id2 := "alert2"

			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)

			_, err = testutil.RunCliSubmit(context.Background(), flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, err = testutil.RunCliStart(context.Background(), flags)
			Expect(err).To(BeNil())

			flags2 := testutil.EmptyFlag()
			flags2 = testutil.WithArgument(flags2, configFile2)
			flags2 = testutil.WithJobName(flags2, id2)

			_, err = testutil.RunCliSubmit(context.Background(), flags2)
			Expect(err).To(BeNil())
			flags2 = testutil.WithArgument(testutil.EmptyFlag(), id2)
			_, err = testutil.RunCliStart(context.Background(), flags2)
			Expect(err).To(BeNil())

			time.Sleep(time.Second * 5)

			content, err := os.ReadFile("/home/gpadmin/output.txt")
			if err != nil {
				fmt.Println(err)
			}
			strContent := string(content)
			Expect(string(strContent)).To(ContainSubstring(("alert becomes JobStatusStopped because stop by user or schedule")))

			content2, err := os.ReadFile("/home/gpadmin/output2.txt")
			if err != nil {
				fmt.Println(err)
			}
			strContent2 := string(content2)
			Expect(string(strContent2)).To(ContainSubstring(("alert2 becomes JobStatusStopped because stop by user or schedule")))

			err = os.Remove("/home/gpadmin/alert_test2.sh")
			Expect(err).To(BeNil())
			err = os.Remove("/home/gpadmin/output2.txt")
			Expect(err).To(BeNil())
		},
			table.Entry("alert if job stop, two jobs at the same time", "end2end_kafka_alert_v3.yml"),
		)

		table.DescribeTable("alert if job stops when net hangs up", func(filename string) {
			f, err := os.Create("/home/gpadmin/alert_test.sh")
			Expect(err).To(BeNil())
			str := `#! /bin/bash -e
echo 'check hang up 1st' >> /home/gpadmin/output.txt
socat - TCP4:www.bing.com:81
echo 'check hang up 2nd' >> /home/gpadmin/output.txt`
			_, err = f.WriteString(str)
			Expect(err).To(BeNil())
			err = f.Chmod(0777)
			Expect(err).To(BeNil())
			err = f.Close()
			Expect(err).To(BeNil())

			configFile := testutil.GetTestDataPath(filename)
			config, err1 := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err1).To(BeNil())
			source := &config.ForeignSourceKafka.Source
			testutil.TruncateTopic(source.Brokers, source.Topic, []int32{0})
			id := "scheduletest"

			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)

			_, err = testutil.RunCliSubmit(context.Background(), flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, err = testutil.RunCliStart(context.Background(), flags)
			Expect(err).To(BeNil())
			time.Sleep(time.Second * 5)

			content, err := os.ReadFile("/home/gpadmin/output.txt")
			if err != nil {
				fmt.Println(err)
			}
			strContent := string(content) // convert content to a 'string'
			Expect(string(strContent)).To(ContainSubstring(("check hang up 1st")))
			Expect(string(strContent)).NotTo(ContainSubstring(("check hang up 2nd")))
		},
			table.Entry("alert if job stop when net hangs up, config v2", "end2end_kafka_alert_hang_v2.yml"),
			table.Entry("alert if job stop when net hangs up, config v3", "end2end_kafka_alert_hang_v3.yml"),
		)
	})

	Describe("retry test when retry will not succeed", func() {
		// Fix issue https://github.com/pivotal/gp-stream-server/issues/869
		table.DescribeTable("retry failing test", func(filename string) {
			testutil.AssertQueryRuns(testdb, "drop table if exists tbl_text_int_bigint;")
			configFile := testutil.GetTestDataPath(filename)
			id := "retry_info_failing"
			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)
			output, err := testutil.RunCliSubmit(context.Background(), flags)
			if err != nil {
				log.Print(string(output))
			}
			Expect(err).NotTo(HaveOccurred())

			log.Printf("Test job retry_info_failing's start time: %v", time.Now())

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			output, err = testutil.RunCliStart(context.Background(), flags)
			if err != nil {
				log.Print(string(output))
			}
			Expect(err).To(HaveOccurred())

			time.Sleep(4 * time.Second) // At least retry 1 time

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			err = testutil.WaitForAddress(ctx, "127.0.0.1:5000")
			Expect(err).To(BeNil())

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, _ = testutil.RunCliStop(context.Background(), flags)
			_, _ = testutil.RunCliRemove(context.Background(), flags)
		},
			table.Entry("retry info failed retry because of no target table", "end2end_kafka_key_value_meta_retry_failed.yml"),
		)
	})

	Describe("retry test", func() {
		table.DescribeTable("retry test", func(filename string) {
			var (
				topic = "test1"
			)
			testutil.AssertQueryRuns(testdb, "create table tbl_my_counter(id bigint, name text, value bigint);")
			testutil.AssertQueryRuns(testdb, "insert into tbl_my_counter values(0,'retry',0);")
			testutil.AssertQueryRuns(testdb, "create table tbl_my_barrier(id bigint primary key);")
			testutil.TruncateTopic(brokers, topic, []int32{0})
			testutil.DropKafkaHistoryTables(testdb)
			defer func() {
				testutil.AssertQueryRuns(testdb, "drop table if exists tbl_my_counter;")
				testutil.AssertQueryRuns(testdb, "drop table if exists tbl_my_barrier;")
			}()
			configFile := testutil.GetTestDataPath(filename)
			id := "retry_info_lost_regression"
			flags := testutil.EmptyFlag()
			flags = testutil.WithArgument(flags, configFile)
			flags = testutil.WithJobName(flags, id)
			output, err := testutil.RunCliSubmit(context.Background(), flags)
			if err != nil {
				log.Print(string(output))
			}
			Expect(err).NotTo(HaveOccurred())

			log.Printf("Test job retry_info_lost_regression's start time: %v", time.Now())

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			output, err = testutil.RunCliStart(context.Background(), flags)
			if err != nil {
				log.Print(string(output))
			}
			Expect(err).NotTo(HaveOccurred())

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			output, err = testutil.RunCliStop(context.Background(), flags)
			if err != nil {
				log.Print(string(output))
			}
			Expect(err).NotTo(HaveOccurred())

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			output, err = testutil.RunCliStart(context.Background(), flags)
			if err != nil {
				log.Print(string(output))
			}
			Expect(err).NotTo(HaveOccurred())
			whenShouldWeCheck := time.After(15 * time.Second)

			// reset the counter, because we started and stopped the job just now.
			testutil.AssertQueryRuns(testdb, "update tbl_my_counter set value=0 where name='retry';")

			// produce 2 conflict messages, so we can encounter an error
			testutil.WriteToTopic([]string{"1", "1"}, brokers, topic, 0, 0, true)

			log.Printf("Test job retry_info_lost_regression's finish all retry time: %v", time.Now())

			<-whenShouldWeCheck
			result := make([]int, 0)
			_ = testdb.Select(&result, "SELECT value from tbl_my_counter where name='retry';")
			log.Printf("retry %d times", result[0]-1)
			Expect(result[0] - 1).To(Equal(3))

			flags = testutil.WithArgument(testutil.EmptyFlag(), id)
			_, _ = testutil.RunCliStop(context.Background(), flags)
			_, _ = testutil.RunCliRemove(context.Background(), flags)
		},
			table.Entry("retry info lost regression", "end2end_retry_info_lost_regression.yml"),
			table.Entry("retry info lost regression", "end2end_retry_info_lost_regression_v3.yml"),
		)
	})
})
