package rabbitmq_test

import (
	"context"
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	samqp "github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/message"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("StreamTest", func() {
	var (
		ctx        context.Context
		cancelFunc context.CancelFunc
		table      = "tbl_rabbitmq_stream_test"
		stream     = "test-stream"
	)
	BeforeEach(func() {
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		fmt.Println("start to create test stream")
		err = testutil.RabbitMQCreateStream(streamEnvironment, stream)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test stream success")

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_stream_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_stream_test(id INT, name TEXT, mobile TEXT);")
	})

	AfterEach(func() {
		fmt.Println("start to delete test stream")
		err := testutil.RabbitMQDeleteStream(streamEnvironment, stream)
		Expect(err).NotTo(HaveOccurred())
		fmt.Println("delete test stream success")
		cancelFunc()
		streamEnvironment.Close()
	})

	It("simple rabbitmq stream test", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv.yml")

		output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))
	})

	It("stream load value with metadata", func() {
		count := 101
		producer, err := streamEnvironment.NewProducer(stream, nil)
		Expect(err).NotTo(HaveOccurred())
		for i := 0; i < count; i++ {
			var message message.StreamMessage
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			message = samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_data_meta.yml")

		output, err := testutil.GpsscliLoad(ctx, configFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		Expect(err).NotTo(HaveOccurred())
		result := []struct {
			Item_name     string
			Item_age      int64
			Stream        string
			Stream_offset int64
		}{}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count))
		for i, r := range result {
			Expect(r.Item_name).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.Item_age).To(Equal(int64(i)))
			Expect(r.Stream).To(Equal(stream))
			Expect(r.Stream_offset).To(Equal(int64(i)))
		}
	})

	It("stream resume from stored offset", func() {
		count := 100
		producer, err := streamEnvironment.NewProducer(stream, nil)
		Expect(err).NotTo(HaveOccurred())
		for i := 0; i < count; i++ {
			var message message.StreamMessage
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			message = samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		consumerName := "test-offset"
		end := 79
		err = testutil.RabbitMQCommitOffset(streamEnvironment, consumerName, stream, int64(end))
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_offset.yml")

		output, err := testutil.GpsscliLoad(ctx, configFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			Item_name     string
			Item_age      int64
			Stream        string
			Stream_offset int64
		}{}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count - 1 - end))

		start := end + 1
		for _, r := range result {
			Expect(r.Item_name).To(Equal(fmt.Sprintf("item-%d", start)))
			Expect(r.Item_age).To(Equal(int64(start)))
			Expect(r.Stream).To(Equal(stream))
			Expect(r.Stream_offset).To(Equal(int64(start)))
			start++
		}
	})

	It("stream resume from stored offset,but force-reset-earliest", func() {
		count := 100
		producer, err := streamEnvironment.NewProducer(stream, nil)
		Expect(err).NotTo(HaveOccurred())
		for i := 0; i < count; i++ {
			var message message.StreamMessage
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			message = samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		consumerName := "test-offset"
		end := 79
		err = testutil.RabbitMQCommitOffset(streamEnvironment, consumerName, stream, int64(end))
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_offset.yml")

		var cmdarg testutil.Flager = testutil.EmptyFlag()
		jobid := testutil.NewJobID()
		cmdarg = testutil.WithArgument(cmdarg, configFile)
		cmdarg = testutil.WithJobName(cmdarg, jobid)
		cmdarg = testutil.WithQeof(cmdarg)
		cmdarg = testutil.WithShow(cmdarg)
		cmdarg = testutil.WithForceResetEarliest(cmdarg)
		output, err := testutil.RunCliLoad(ctx, cmdarg)

		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			Item_name     string
			Item_age      int64
			Stream        string
			Stream_offset int64
		}{}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count))

		for i, r := range result {
			Expect(r.Item_name).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.Item_age).To(Equal(int64(i)))
			Expect(r.Stream).To(Equal(stream))
			Expect(r.Stream_offset).To(Equal(int64(i)))
		}
	})

	It("stream resume from stored offset,but force-reset-latest", func() {
		count := 100
		producer, err := streamEnvironment.NewProducer(stream, nil)
		Expect(err).NotTo(HaveOccurred())
		for i := 0; i < count; i++ {
			var message message.StreamMessage
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			message = samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		consumerName := "test-offset"
		end := 79
		err = testutil.RabbitMQCommitOffset(streamEnvironment, consumerName, stream, int64(end))
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_offset.yml")

		var cmdarg testutil.Flager = testutil.EmptyFlag()
		jobid := testutil.NewJobID()
		cmdarg = testutil.WithArgument(cmdarg, configFile)
		cmdarg = testutil.WithJobName(cmdarg, jobid)
		cmdarg = testutil.WithQeof(cmdarg)
		cmdarg = testutil.WithShow(cmdarg)
		cmdarg = testutil.WithForceResetLatest(cmdarg)
		output, err := testutil.RunCliLoad(ctx, cmdarg)

		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			Item_name     string
			Item_age      int64
			Stream        string
			Stream_offset int64
		}{}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(0))
	})

	It("stream start -> stop -> resume", func() {
		producer, err := streamEnvironment.NewProducer(stream, nil)
		Expect(err).NotTo(HaveOccurred())
		// 1. produce 50 records
		for i := 0; i < 50; i++ {
			var message message.StreamMessage
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			message = samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_offset.yml")

		// 2. submit and start
		var cmdarg testutil.Flager = testutil.EmptyFlag()
		jobid := testutil.NewJobID()
		cmdarg = testutil.WithArgument(cmdarg, configFile)
		cmdarg = testutil.WithJobName(cmdarg, jobid)
		cmdarg = testutil.WithShow(cmdarg)
		go func() {
			defer GinkgoRecover()
			output, err := testutil.RunCliSubmit(ctx, cmdarg)
			gpss.Glogger.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			cmdarg = testutil.EmptyFlag()
			cmdarg = testutil.WithArgument(cmdarg, jobid)
			output, err = testutil.RunCliStart(ctx, cmdarg)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())
		}()

		time.Sleep(500 * time.Millisecond)

		// 3. stop it
		cmdarg = testutil.EmptyFlag()
		cmdarg = testutil.WithArgument(cmdarg, jobid)
		output, err := testutil.RunCliStop(ctx, cmdarg)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		// 4. produce another 50 records
		for i := 50; i < 100; i++ {
			var message message.StreamMessage
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			message = samqp.NewMessage([]byte(body))
			err = producer.Send(message)
			Expect(err).NotTo(HaveOccurred())
		}

		// 5. resume job and wait completed
		cmdarg = testutil.EmptyFlag()
		cmdarg = testutil.WithArgument(cmdarg, jobid)
		cmdarg = testutil.WithQeof(cmdarg)
		output, err = testutil.RunCliStart(ctx, cmdarg)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		cmdarg = testutil.EmptyFlag()
		cmdarg = testutil.WithArgument(cmdarg, jobid)
		output, err = testutil.RunCliWait(ctx, cmdarg)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			Item_name     string
			Item_age      int64
			Stream        string
			Stream_offset int64
		}{}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(100))

		for i, r := range result {
			Expect(r.Item_name).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.Item_age).To(Equal(int64(i)))
			Expect(r.Stream).To(Equal(stream))
		}
	})
})
