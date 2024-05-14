package plugin_test

import (
	"context"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("RabbitmqTransformerTest", func() {
	var (
		ctx        context.Context
		cancelFunc context.CancelFunc
		table      = "tbl_plugin_test"
		queue      = "test-queue"
	)
	BeforeEach(func() {
		if !testutil.SupportRabbitMQ() {
			Skip("current os doesn't support rabbitmq job,skip rabbitmq tests...")
			return
		}
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		fmt.Println("start to create test queue")
		err = testutil.RabbitMQCreateQueue(amqpConnection, queue)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test queue success")

		var output <-chan string
		// because plugin can only be loaded once, so we need to restart gpss before every case...
		gpssCommand, output, err = testutil.StartDefaultGpssServerWithoutTest(suiteContext, testutil.EmptyFlag())
		go func() {
			for s := range output {
				fmt.Println(s)
			}
		}()
		Expect(err).NotTo(HaveOccurred())

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_plugin_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_plugin_test(A INT, B INT, C INT);")
	})

	AfterEach(func() {
		testutil.ShutdownGpssWithoutTest(gpssCommand)
		fmt.Println("start to delete test queue")
		err := testutil.RabbitMQDeleteQueue(amqpConnection, queue)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("delete test queue success")
		cancelFunc()
	})

	It("rabbitmq queue simple transformer test", func() {
		count := 21
		ch, err := amqpConnection.Channel()
		Expect(err).NotTo(HaveOccurred())
		defer ch.Close()
		for i := 0; i < count; i++ {
			body := fmt.Sprintf(`{"A": %d, "B": %d}`, i, 10+i)
			err := ch.PublishWithContext(
				suiteContext,
				"",    // exchange
				queue, // routing key
				false, // mandatory
				false, // immediate
				amqp.Publishing{
					ContentType:   "application/json",
					Body:          []byte(body),
					CorrelationId: fmt.Sprintf("correlationId-%d", i),
				})
			Expect(err).NotTo(HaveOccurred())
		}

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_transformer.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			A int
			B int
			C int
		}{}
		_ = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", table))
		Expect(len(result)).To(Equal(count))

		for i := 0; i < count; i++ {
			r := result[i]
			Expect(r.A).To(Equal(i))
			Expect(r.B).To(Equal(i + 10))
			Expect(r.C).To(Equal(r.A + r.B))
		}
	})

	It("rabbitmq queue simple transformer reject test", func() {
		count := 21
		ch, err := amqpConnection.Channel()
		Expect(err).NotTo(HaveOccurred())
		defer ch.Close()
		for i := 0; i < count; i++ {
			body := fmt.Sprintf(`{"A": %d, "B": %d}`, i, 10+i)
			err := ch.PublishWithContext(
				suiteContext,
				"",    // exchange
				queue, // routing key
				false, // mandatory
				false, // immediate
				amqp.Publishing{
					ContentType:   "application/json",
					Body:          []byte(body),
					CorrelationId: fmt.Sprintf("correlationId-%d", i),
				})
			Expect(err).NotTo(HaveOccurred())
		}

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_transformer_reject.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			A int
			B int
			C int
		}{}
		_ = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", table))
		Expect(len(result)).To(Equal(0))
	})

	It("rabbitmq queue simple transformer init error test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_transformer_init_error.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error init transformer"))
	})

	It("rabbitmq queue simple transformer wrong so test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_transformer_wrong_so.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})

	It("rabbitmq queue simple transformer wrong init func test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_transformer_wrong_init_func.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})

	It("rabbitmq queue simple transformer wrong transform func test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_transformer_wrong_transform_func.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})
})
