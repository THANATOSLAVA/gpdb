package plugin_test

import (
	"context"
	"fmt"
	"time"

	samqp "github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"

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
		stream     = "test-stream"
	)
	BeforeEach(func() {
		if !testutil.SupportRabbitMQ() {
			Skip("current os doesn't support rabbitmq job,skip rabbitmq tests...")
			return
		}

		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		fmt.Println("start to create test stream")
		err = testutil.RabbitMQCreateStream(streamEnvironment, stream)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test stream success")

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
		fmt.Println("start to delete test stream")
		err := testutil.RabbitMQDeleteStream(streamEnvironment, stream)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("delete test stream success")
		cancelFunc()
	})

	It("rabbitmq stream simple transformer test", func() {
		count := 21
		producer, err := streamEnvironment.NewProducer(stream, nil)
		Expect(err).NotTo(HaveOccurred())
		for i := 0; i < count; i++ {
			body := fmt.Sprintf(`{"A": %d, "B": %d}`, i, 10+i)
			message := samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_transformer.yml")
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

	It("rabbitmq stream simple transformer reject test", func() {
		count := 21
		producer, err := streamEnvironment.NewProducer(stream, nil)
		Expect(err).NotTo(HaveOccurred())
		for i := 0; i < count; i++ {
			body := fmt.Sprintf(`{"A": %d, "B": %d}`, i, 10+i)
			message := samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_transformer_reject.yml")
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

	It("rabbitmq stream simple transformer init error test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_transformer_init_error.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error init transformer"))
	})

	It("rabbitmq stream simple transformer wrong so test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_transformer_wrong_so.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})

	It("rabbitmq stream simple transformer wrong init func test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_transformer_wrong_init_func.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})

	It("rabbitmq stream simple transformer wrong transform func test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_transformer_wrong_transform_func.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})
})
