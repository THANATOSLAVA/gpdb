package retry_test

import (
	"context"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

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

		for line := range output {
			matchers.ProcessString(line)
			if matchers.AllMatched() {
				return
			}
		}
		Fail("Not all messages matched")
	})

	It("segment reject limit reached, retry 2 times", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		cmd, output, err := testutil.StartDefaultGpssServer(ctx, testutil.EmptyFlag())
		Expect(err).To(BeNil())
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(cmd)
			cancel()
		}()
		testdb.Exec("DROP TABLE IF EXISTS tbl_1_column_int")
		testdb.Exec("CREATE TABLE tbl_1_column_int(c1 int)")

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
		for line := range output {
			matchers.ProcessString(line)
			if matchers.AllMatched() {
				return
			}
		}

		Fail("Not all messages matched")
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
			{Pattern: "connect: connection refused", Expected: 10},
		})

		for line := range output {
			matchers.ProcessString(line)
			message := matchers.Message()
			if message != "" {
				Fail(message)
			}

			if matchers.AllMatched() {
				return
			}
		}
		Fail("Not all messages matched")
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
		_, err = testutil.RunCliStart(ctx, flags)
		Expect(err).NotTo(BeNil())

		time.Sleep(time.Second)
		_, err = testutil.RunCliRemove(ctx, flags)
		Expect(err).To(BeNil())

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Schedule job .* to retry in 100ms", Expected: 1},
			{Pattern: "connect: connection refused", Expected: 1},
			{Pattern: "Job retry_remove doesn't exist anymore", Expected: 1},
		})

		for line := range output {
			matchers.ProcessString(line)
			if matchers.AllMatched() {
				return
			}
		}
		Fail("Not all messages matched")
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
		_, err = testutil.RunCliStart(ctx, flags)
		Expect(err).NotTo(BeNil())

		matchers := testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Schedule job .* to retry in 100ms", Expected: 10},
			{Pattern: "connect: connection refused", Expected: 10},
		})

		for line := range output {
			matchers.ProcessString(line)
			if matchers.AllMatched() {
				break
			}
		}
		if !matchers.AllMatched() {
			Fail("Not all messages matched")
		}

		// replace job with another schedule, old schedule is replaced with new schedule.
		configFile = testutil.GetTestDataPath("end2end_retry_unlimited_no_db_replace.yml")
		flags = testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobid)
		flags = testutil.WithForce(flags)
		_, err = testutil.RunCliSubmit(ctx, flags)
		Expect(err).To(BeNil())
		time.Sleep(time.Second)
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
		_, err = testutil.RunCliStart(ctx, flags)

		matchers = testutil.NewMultiMatcher([]testutil.Matcher{
			{Pattern: "Job retry_replace has been replaced, stop old schedule", Expected: 1},
			{Pattern: "Job retry_replace has . times of retry", Expected: 5},
			{Pattern: "Schedule job retry_replace to retry in 200ms", Expected: 5},
			{Pattern: "connect: connection refused", Expected: 6},
		})

		for line := range output {
			matchers.ProcessString(line)
			if matchers.AllMatched() {
				return
			}
		}
		Fail("Not all messages matched")
	})
})
