package s3_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("s3 end to end integration tests", func() {
	Describe("s3 load end_to_end runs successfully", func() {
		var (
			ctx  context.Context
			canl context.CancelFunc
		)
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS s3_target;")
			ctx, canl = context.WithTimeout(totalCtx, time.Minute)
		})

		It("load 3 lines from S3 file into database", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			defer canl()
			numLines := 3
			/* data is:
			`name,1
			hello,2
			world,3`
			*/

			configFile := testutil.GetTestDataPath("v3_simple_correct_s3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from s3_target;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})
		It("update 3 lines from S3 file into database, 1 line matches", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			testhelper.AssertQueryRuns(testdb, "insert into s3_target values ('susan', 1), ('tom', 4)")
			defer canl()
			numLines := 2

			configFile := testutil.GetTestDataPath("v3_simple_correct_update_s3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from s3_target;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})
		It("merge 3 lines from S3 file into database, 4 line matches", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			testhelper.AssertQueryRuns(testdb, "insert into s3_target values ('susan', 1), ('tom', 4)")
			defer canl()
			numLines := 4

			configFile := testutil.GetTestDataPath("v3_simple_correct_merge_s3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from s3_target;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})
		/* For gpdb5 or lower version og gpdb6 'config_server=' is not supported, so the s3 will still get
		parameters from 'config=local.conf', for gpdb6 which supports 'config_server=' shall get parameters
		from gpss http/https server. Both of them shall succeed */
		It("load 3 lines from S3 file into database with both conf= and conf_server=", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS s3_target_both_param;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target_both_param(c1 TEXT, c2 int);")
			defer canl()
			numLines := 3
			// save s3 accessid and secret from CI vault
			// get them from environment variable
			// replace s3param_accessid and  s3param_secret in yml
			s3id := os.Getenv("S3-ACCESS-ID")
			s3key := os.Getenv("S3-ACCESS-KEY")
			configFile := testutil.GetTestDataPath("v3_simple_correct_s3_with_params.yaml")
			configFileBytes, err := os.ReadFile(configFile)
			Expect(err).NotTo(HaveOccurred())
			configFileString := string(configFileBytes)
			configFileString = strings.Replace(configFileString, "s3param_accessid", s3id, 1)
			configFileString = strings.Replace(configFileString, "s3param_secret", s3key, 1)
			s3ConfigPath := "/tmp/v3_simple_correct_s3_with_params.yaml"
			err = os.WriteFile(s3ConfigPath, []byte(configFileString), 0666)
			Expect(err).NotTo(HaveOccurred())
			flag := testutil.WithArgument(testutil.EmptyFlag(), s3ConfigPath)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from s3_target_both_param;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load n lines from file into database by v3 job config without error limit", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			defer canl()
			numLines := 5

			configFile := testutil.GetTestDataPath("v3_simple_error_limit_s3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from s3_target;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load data by v3 job config without error limit and expect failed", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			defer canl()

			configFile := testutil.GetTestDataPath("v3_simple_error_limit2_s3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).NotTo(BeNil())
		})

		It("Stop loading large number from S3 file into database", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS s3_number;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_number(num int);")
			defer canl()

			configFile := testutil.GetTestDataPath("v3_simple_large_number_s3.yaml")
			jobid := "large_stop"
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobid)
			_, err := testutil.RunCliSubmit(ctx, flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
			_, err = testutil.RunCliStart(ctx, flags)
			Expect(err).To(BeNil())

			got, err := testutil.RunCliList(ctx, testutil.EmptyFlag())
			Expect(err).To(BeNil())
			Expect(string(got)).To(MatchRegexp(jobid + ".*JOB_RUNNING"))
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
			startStop := time.Now()
			o, err := testutil.RunCliStop(ctx, flags)
			Expect(err).To(BeNil(), string(o))
			endStop := time.Now()
			/* 8 seconds should be long enough, the actually time may be very short.
			But we don't want it to be a flaky case */
			Expect(endStop.Sub(startStop).Seconds() < 8).To(BeTrue())
		})
		It("DryRun load 3 lines from S3 file into database", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			defer canl()

			configFile := testutil.GetTestDataPath("v3_simple_correct_s3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			got, err := testutil.RunCliDryRun(ctx, flag)
			Expect(err).To(BeNil())
			Expect(strings.Contains(string(got), "SELECT COUNT(*) FROM gp_read_error_log('\"public\".\"s3ext_")).To(BeTrue())
			// print DryRun results example with simple yaml.
			fmt.Printf("%v\n", string(got))
		})
		It("DryRun merge 3 lines from S3 file into database", func() {
			Skip("Skipping s3 test suite")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			defer canl()

			configFile := testutil.GetTestDataPath("v3_simple_merge_s3dryrun.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			got, err := testutil.RunCliDryRun(ctx, flag)
			Expect(err).To(BeNil())
			Expect(strings.Contains(string(got), "SELECT COUNT(*) FROM gp_read_error_log('\"public\".\"s3ext_")).To(BeTrue())
			// print DryRun results example with merge mode and mappings.
			fmt.Printf("%v\n", string(got))
		})
	})

	Describe("s3 job prepare and teardown task test", func() {
		var (
			ctx  context.Context
			canl context.CancelFunc
		)
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS s3_target;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			ctx, canl = context.WithTimeout(totalCtx, time.Minute)
		})

		It("execute prepare and teardown task with correct statement", func() {
			Skip("Skipping s3 test suite")
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_s3_task_correct_v3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from s3_target where c1='correct_task_sql';")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(2))
		})

		It("execute prepare task but not teardown task when job fail", func() {
			Skip("Skipping s3 test suite")
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_s3_task_correct_job_fail_v3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).NotTo(BeNil())

			// check prepare is executed
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from s3_target where c1='prepare_sql';")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))

			// check teardown will be executed
			result1 := make([]int, 0)
			err = testdb.Select(&result1, "SELECT count(*) from s3_target where c1='teardown_sql';")
			Expect(err).To(BeNil())
			Expect(result1[0]).To(Equal(1))
		})

		It("execute prepare task with incorrect statement", func() {
			Skip("Skipping s3 test suite")
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_s3_task_incorrect_prepare_v3.yaml")
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("relation \"not_exist_tbl\" does not exist"))
		})

		It("execute teardown task with incorrect statement", func() {
			Skip("Skipping s3 test suite")
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_s3_task_incorrect_teardown_v3.yaml")
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("relation \"not_exist_tbl\" does not exist"))
		})
	})
})
