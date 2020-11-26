package retry_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/server/job"
)

func matchAll(matchers *testutil.MultiMatcher, output <-chan string) bool {
	for line := range output {
		matchers.ProcessString(line)
		if matchers.AllMatched() {
			return true
		}
	}
	return false
}

var _ = Describe("auto retry test suite", func() {
	It("open db failed, retry 2 times", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()

		configFile := testutil.GetTestDataPath("end2end_retry_2_no_db.yml")
		_, err = testutil.GpsscliLoad(ctx, configFile)
		Expect(err).NotTo(BeNil())

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Job .* has . times of retry", Expected: 2},
			{Pattern: "Schedule job .* to retry in 100ms", Expected: 2},
			{Pattern: "connect: connection refused", Expected: 2},
		})

		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")
	})

	It("segment reject limit reached, retry 2 times", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()
		_, err = testdb.Exec("DROP TABLE IF EXISTS tbl_1_column_int")
		Expect(err).To(BeNil())
		_, err = testdb.Exec("CREATE TABLE tbl_1_column_int(c1 int)")
		Expect(err).To(BeNil())

		numLines := 1000
		messages := make([]string, numLines)
		for i := 0; i < numLines; i++ {
			messages[i] = fmt.Sprintf("abc%d", i)
		}
		testutil.WriteDataToFile("/tmp/data.csv", messages)

		configFile := testutil.GetTestDataPath("end2end_file_retry_2_error_limit.yml")
		_, err = testutil.GpsscliLoad(ctx, configFile)
		Expect(err).NotTo(BeNil())

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Schedule job .* to retry in 500ms", Expected: 2},
			{Pattern: "[Ss]egment reject limit reached", Expected: 3},
		})

		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")
	})

	It("open db, keep retrying", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()

		configFile := testutil.GetTestDataPath("end2end_retry_unlimited_no_db.yml")
		_, err = testutil.GpsscliLoad(ctx, configFile)
		Expect(err).NotTo(BeNil())

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Job .* has . times of retry", Expected: 0},
			{Pattern: "Schedule job .* to retry in 100ms", Expected: 10},
			{Pattern: "connect: connection refused", Expected: 11}, // add a new matcher. must be more than or less than
		})

		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")
	})

	It("open db, keep retrying, remove in the middle", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()

		jobid := "retry_remove"
		configFile := testutil.GetTestDataPath("end2end_retry_unlimited_no_db.yml")
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobid)
		_, err = testutil.RunCliSubmit(ctx, flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
		got, err := testutil.RunCliStart(ctx, flags)
		Expect(err).NotTo(BeNil())
		Expect(string(got)).To(MatchRegexp("start job: %s failed, .*connection refused", jobid))

		time.Sleep(time.Second)
		_, err = testutil.RunCliRemove(ctx, flags)
		Expect(err).To(BeNil())

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Schedule job .* to retry in 100ms", Expected: 1},
			{Pattern: "connect: connection refused", Expected: 1},
			{Pattern: "Job retry_remove doesn't exist anymore", Expected: 1},
		})

		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")
	})

	It("open db, keep retrying, replace in the middle", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*15)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()

		jobid := "retry_replace"
		configFile := testutil.GetTestDataPath("end2end_retry_unlimited_no_db.yml")
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobid)
		_, err = testutil.RunCliSubmit(ctx, flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
		got, err := testutil.RunCliStart(ctx, flags)
		Expect(err).NotTo(BeNil())
		Expect(string(got)).To(MatchRegexp("start job: %s failed, .*connection refused", jobid))

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Schedule job .* to retry in 100ms", Expected: 10},
			{Pattern: "connect: connection refused", Expected: 10},
		})

		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")

		// replace job with another schedule, old schedule is replaced with new schedule.
		configFile = testutil.GetTestDataPath("end2end_retry_unlimited_no_db_replace.yml")
		flags = testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobid)
		flags = testutil.WithForce(flags)
		_, err = testutil.RunCliSubmit(ctx, flags)
		Expect(err).To(BeNil())
		time.Sleep(time.Second)
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
		_, _ = testutil.RunCliStart(ctx, flags)

		matchers = testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Job retry_replace has been replaced, stop old schedule", Expected: 1},
			{Pattern: "Job retry_replace has . times of retry", Expected: 5},
			{Pattern: "Schedule job retry_replace to retry in 200ms", Expected: 5},
			{Pattern: "connect: connection refused", Expected: 5},
		})

		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")
	})

	It("start multiple jobs with retry schedule", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute*15)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()
		_, err = testdb.Exec("DROP TABLE IF EXISTS tbl_1_column_int")
		Expect(err).To(BeNil())
		_, err = testdb.Exec("CREATE TABLE tbl_1_column_int(c1 int)")
		Expect(err).To(BeNil())
		filename := "/tmp/data.csv"

		// First time file not found error
		os.Remove(filename)
		jobid1 := "job_error_limit"
		configFile := testutil.GetTestDataPath("end2end_file_retry_2_error_limit.yml")
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobid1)
		flags = testutil.WithShow(flags)
		_, err = testutil.RunCliLoad(ctx, flags)
		Expect(err).NotTo(BeNil())

		// Create a fifo to stall job_error_limit during retry
		_ = syscall.Mkfifo(filename, 0644)

		jobid2 := "job_no_db"
		configFile = testutil.GetTestDataPath("end2end_retry_2_no_db.yml")
		flags = testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobid2)
		_, err = testutil.RunCliSubmit(ctx, flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobid2)
		got, err := testutil.RunCliStart(ctx, flags)
		Expect(err).NotTo(BeNil())
		Expect(string(got)).To(MatchRegexp("start job: %s failed, .*connection refused", jobid2))

		f, err := os.OpenFile(filename, os.O_WRONLY, os.ModeNamedPipe)
		Expect(err).To(BeNil())
		defer func() {
			os.Remove(filename)
		}()

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Job job_error_limit has 2 times of retry", Expected: 1},
			{Pattern: "Schedule job job_error_limit to retry in 500ms", Expected: 1},
			{Pattern: "Job job_no_db has . times of retry", Expected: 2},
			{Pattern: "Schedule job job_no_db to retry in 100ms", Expected: 2},
			{Pattern: "connect: connection refused", Expected: 2},
		})

		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")

		// Write data to name pipe and close, unpause job_error_limit
		for i := 0; i < 100; i++ {
			_, _ = f.Write([]byte("aaaaa\n"))
		}
		f.Close()

		// Wait for job_error_limit to restart
		time.Sleep(time.Second)
		f, err = os.OpenFile(filename, os.O_WRONLY, os.ModeNamedPipe)
		Expect(err).To(BeNil())
		_, err = f.Write([]byte("123456"))
		Expect(err).To(BeNil())
		f.Close()

		matchers = testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Job: job_error_limit error pq: [Ss]egment reject limit reached", Expected: 1},
			{Pattern: "Job job_error_limit has 1 times of retry", Expected: 1},
			{Pattern: "Schedule job job_error_limit to retry in 500ms", Expected: 1},
			{Pattern: "Job job_error_limit finished, inserted 1, rejected 0", Expected: 1},
		})
		Expect(matchAll(matchers, output)).To(BeTrue(), "Not all messages matched")
	})

	It("segment reject limit reached, start in the middle", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()
		_, err = testdb.Exec("DROP TABLE IF EXISTS tbl_1_column_int")
		Expect(err).To(BeNil())
		_, err = testdb.Exec("CREATE TABLE tbl_1_column_int(c1 int)")
		Expect(err).To(BeNil())

		result := make(chan bool)
		go func() {
			matchers := testutil.NewMultiMatcher([]testutil.Matcher{
				{Pattern: "Schedule job .* to retry in 2s", Expected: 1},
				{Pattern: "[Ss]egment reject limit reached", Expected: 2},
				{Pattern: "Job .* has been started during retry interval, stop schedule", Expected: 1},
			})
			result <- matchAll(matchers, output)
		}()

		// Create a fifo to stall job_error_limit during retry
		filename := "/tmp/data.fifo"
		_ = os.Remove(filename)
		Expect(syscall.Mkfifo(filename, 0644)).To(BeNil())

		configFile := testutil.GetTestDataPath("end2end_file_retry_1_fifo.yml")
		jobid := job.NewJobID()
		cmdarg := testutil.EmptyFlag()
		cmdarg = testutil.WithArgument(cmdarg, configFile)
		cmdarg = testutil.WithJobName(cmdarg, jobid)
		_, err = testutil.RunCliSubmit(ctx, cmdarg)
		Expect(err).To(BeNil())

		cmdarg = testutil.WithArgument(testutil.EmptyFlag(), jobid)
		_, err = testutil.RunCliStart(ctx, cmdarg)
		Expect(err).To(BeNil())

		// Write error data to trigger the first error limit.
		buf := &bytes.Buffer{}
		numLines := 1000
		for i := 0; i < numLines; i++ {
			fmt.Fprintf(buf, "abc%d\n", i)
		}
		f, err := os.OpenFile(filename, os.O_WRONLY, 0)
		Expect(err).To(BeNil())
		_, _ = f.Write(buf.Bytes())
		f.Close()

		// Wait for job to fail for the first time
		_, _ = testutil.RunCliWait(ctx, cmdarg)

		// Job should be scheduled to retry, immediately start the job again.
		// Job should hang as we don't write data to the fifo.
		_, err = testutil.RunCliStart(ctx, cmdarg)
		Expect(err).To(BeNil())

		// Wait for the retry interval to expire, attempt to retry but found
		// the same job is already started.
		time.Sleep(time.Second * 2)

		// Write error data again to let the job fail.
		f, err = os.OpenFile(filename, os.O_WRONLY, 0)
		Expect(err).To(BeNil())
		_, _ = f.Write(buf.Bytes())
		f.Close()

		matched := <-result
		Expect(matched).To(BeTrue(), "Not all messages matched")
	})
})
