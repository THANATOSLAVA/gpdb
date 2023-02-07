package rabbitmq_test

import (
	"context"
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	amqp "github.com/rabbitmq/amqp091-go"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("QueueTest", func() {
	var (
		ctx        context.Context
		cancelFunc context.CancelFunc
		table      = "tbl_rabbitmq_queue_test"
		queue      = "test-queue"
	)
	BeforeEach(func() {
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		fmt.Println("start to create test queue")
		err = testutil.RabbitMQCreateQueue(amqpConnection, queue)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test queue success")

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_queue_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_queue_test(id INT, name TEXT, mobile TEXT);")
	})

	AfterEach(func() {
		fmt.Println("start to delete test queue")
		err := testutil.RabbitMQDeleteQueue(amqpConnection, queue)
		Expect(err).To(BeNil())
		fmt.Println("delete test queue success")
		cancelFunc()
	})

	It("simple rabbitmq queue test", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(amqpConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_correct_csv.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))
	})

	It("queue load value with metadata", func() {
		count := 101
		ch, err := amqpConnection.Channel()
		Expect(err).NotTo(HaveOccurred())
		defer ch.Close()

		for i := 0; i < count; i++ {
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			err = ch.Publish(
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

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, queue text, correlation_id text);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_data_meta.yml")

		_, output, err := testutil.GpsscliLoad(ctx, configFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		Expect(err).To(BeNil())
		result := []struct {
			Item_name      string
			Item_age       int64
			Queue          string
			Correlation_id string
		}{}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(count))
		for i, r := range result {
			Expect(r.Item_name).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.Item_age).To(Equal(int64(i)))
			Expect(r.Queue).To(Equal(queue))
			Expect(r.Correlation_id).To(Equal(fmt.Sprintf("correlationId-%d", i)))
		}
	})

	It("simple rabbitmq queue test,strong consistency", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(amqpConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_strong_consistency.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(output).To(ContainSubstring("consistency:strong is not supported for rabbitmq queue job"))
	})
})
