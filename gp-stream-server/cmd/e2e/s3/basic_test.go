package s3_test

import (
	"context"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"time"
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
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			defer canl()
			numLines := 3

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

		It("load n lines from file into database by v3 job config without error limit", func() {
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
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE s3_target(c1 TEXT, c2 int);")
			defer canl()

			configFile := testutil.GetTestDataPath("v3_simple_error_limit2_s3.yaml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).NotTo(BeNil())
		})
	})
})
