package rabbitmq_test

import (
	"context"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("Basic", func() {
	var (
		rabbitmqClient *RabbitMQClient
		ctx            context.Context
		cancelFunc     context.CancelFunc
	)
	BeforeEach(func() {
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		rabbitmqClient, err = NewRabbitMQClient(rabbitmqCon, "queue_gpss")
		Expect(err).ShouldNot(HaveOccurred())

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl1;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl1(c1 INT, c2 TEXT);")
	})

	AfterEach(func() {
		rabbitmqClient.Close()
		cancelFunc()
	})

	It("simple rabbitmq test", func() {
		for i := 0; i < 100; i++ {
			err := rabbitmqClient.Publish(fmt.Sprintf("%d,note%d", i, i))
			Expect(err).ShouldNot(HaveOccurred())
		}

		jobConfigFile := testutil.GetTestDataPath("simple_rabbitmq_correct_1.yml")
		submitJob(ctx, jobConfigFile, "simple_rabbitmq_correct_1")
		startJob(ctx, "simple_rabbitmq_correct_1", true, false)
		time.Sleep(5 * time.Second)

		result := make([]int, 0)
		_ = testDB.Select(&result, "SELECT count(*) FROM tbl1")
		Expect(result[0]).To(Equal(100))
	})
})
