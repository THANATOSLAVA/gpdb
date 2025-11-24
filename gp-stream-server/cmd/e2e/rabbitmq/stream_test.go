package rabbitmq_test

import (
	"context"
	"fmt"
	"log"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
	samqp "github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/message"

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
		tableSSL   = "tbl_rabbitmq_stream_ssl_test"
		stream     = "test-stream"
		streamSSL  = "test-stream-ssl"
	)
	BeforeEach(func() {
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		fmt.Println("start to create test stream")
		err = testutil.RabbitMQCreateStream(streamEnvironment, stream)
		Expect(err).ShouldNot(HaveOccurred())
		err = testutil.RabbitMQCreateStream(streamTlsEnvironment, streamSSL)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test stream success")

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_stream_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_stream_test(id INT, name TEXT, mobile TEXT);")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_stream_ssl_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_stream_ssl_test(id INT, name TEXT, mobile TEXT);")
	})

	AfterEach(func() {
		fmt.Println("start to delete test stream")
		err := testutil.RabbitMQDeleteStream(streamEnvironment, stream)
		Expect(err).NotTo(HaveOccurred())

		sslerr := testutil.RabbitMQDeleteStream(streamTlsEnvironment, streamSSL)
		Expect(sslerr).NotTo(HaveOccurred())
		fmt.Println("delete test stream success")
		stopAllJobs(ctx)
		removeAllJobs(ctx)
		cancelFunc()
		streamEnvironment.Close()
		streamTlsEnvironment.Close()
	})

	It("simple rabbitmq stream test", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))
	})

	It("running_duration rabbitmq stream test, should stop before sql finish", func() {
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_running_duration.yml")
		var jobName = "end2end_rabbitmq_stream_running_duration"

		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobName)
		_, err := testutil.RunCliSubmit(ctx, flags)
		Expect(err).To(BeNil())
		// start job1
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobName)
		_, err = testutil.RunCliStart(ctx, flags)
		Expect(err).To(BeNil())

		time.Sleep(time.Second * 7)
		flag := testutil.EmptyFlag()
		cmdarg := testutil.WithArgument(flag, jobName)
		got, err := testutil.RunCliStatus(context.Background(), cmdarg)
		Expect(err).To(BeNil(), string(got))
		Expect(string(got)).NotTo(ContainSubstring(("JOB_RUNNING")))
	})

	It("simple rabbitqm stream start and try to truncate without stop job", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv.yml")
		id := "simple_rabbitmq_stream_test"

		flags := testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, jobConfigFile)
		flags = testutil.WithJobName(flags, id)

		_, err := testutil.RunCliSubmit(context.Background(), flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), id)
		_, err = testutil.RunCliStart(ctx, flags)
		Expect(err).To(BeNil())
		flags = testutil.EmptyFlag()
		flags = testutil.WithAll(flags)
		listString, _ := testutil.RunCliList(context.Background(), flags)
		fmt.Printf("The list result is %s\n", listString)
		truncateSql := fmt.Sprintf("truncate %s", table)
		_, err = testDB.Exec(truncateSql)
		Expect(err).NotTo(HaveOccurred())
		flags = testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, id)
		_, err = testutil.RunCliStop(context.Background(), flags)
		Expect(err).To(BeNil())
	})

	It("simple rabbitmq stream test with GBK", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStreamWithGBK(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv_GBK.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))
	})

	It("simple rabbitmq stream test with SSL", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamTlsEnvironment, streamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv_with_ssl.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", tableSSL))
		Expect(result[0]).To(Equal(count))
	})

	It("simple rabbitmq stream test with SSL with strong consistency", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamTlsEnvironment, streamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv_with_ssl_consistency_strong.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", tableSSL))
		Expect(result[0]).To(Equal(count))
	})

	It("simple rabbitmq stream test with incomplete config", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamTlsEnvironment, streamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv_with_incomplete_config.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("certificate misconfiguration"))
	})

	It("simple rabbitmq stream test server name not exist", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamTlsEnvironment, streamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_server_name_not_exist.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("ServerName does not exist"))
	})

	It("simple rabbitmq stream test key file and the certificate file are reversed", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamTlsEnvironment, streamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_mistake_csv_with_ssl.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("loading certfile or keyfile failed"))
	})

	It("simple rabbitmq stream test username and password specified repeatedly", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToStream(streamTlsEnvironment, streamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_username_and_password_specified_repeatedly.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("Username and password do not need to be specified for SSL connection"))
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

		_, output, err := testutil.GpsscliLoad(ctx, configFile)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			Stream       string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count))
		for i, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.ItemAge).To(Equal(int64(i)))
			Expect(r.Stream).To(Equal(stream))
			Expect(r.StreamOffset).To(Equal(int64(i)))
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
		err = testutil.RabbitMQCommitOffsetForStream(streamEnvironment, consumerName, stream, int64(end))
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_offset.yml")

		_, output, err := testutil.GpsscliLoad(ctx, configFile)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			Stream       string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count - 1 - end))

		start := end + 1
		for _, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", start)))
			Expect(r.ItemAge).To(Equal(int64(start)))
			Expect(r.Stream).To(Equal(stream))
			Expect(r.StreamOffset).To(Equal(int64(start)))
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
		err = testutil.RabbitMQCommitOffsetForStream(streamEnvironment, consumerName, stream, int64(end))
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
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			Stream       string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count))

		for i, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.ItemAge).To(Equal(int64(i)))
			Expect(r.Stream).To(Equal(stream))
			Expect(r.StreamOffset).To(Equal(int64(i)))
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
		err = testutil.RabbitMQCommitOffsetForStream(streamEnvironment, consumerName, stream, int64(end))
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

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			Stream       string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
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
			Expect(err).To(BeNil(), string(output))
		}()

		time.Sleep(500 * time.Millisecond)

		// 3. stop it
		cmdarg = testutil.EmptyFlag()
		cmdarg = testutil.WithArgument(cmdarg, jobid)
		output, _ := testutil.RunCliStop(ctx, cmdarg)
		fmt.Println(string(output))
		_, err = testutil.WaitJob(ctx, jobid)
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
		Expect(err).To(BeNil(), string(output))

		cmdarg = testutil.EmptyFlag()
		cmdarg = testutil.WithArgument(cmdarg, jobid)
		output, err = testutil.RunCliWait(ctx, cmdarg)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			Stream       string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(100))

		for i, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.ItemAge).To(Equal(int64(i)))
			Expect(r.Stream).To(Equal(stream))
		}
	})

	It("simple rabbitmq stream test with strong consistency", func() {
		count := 40
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_strong_consistency.yml")
		historyTable, err := getHistoryTable(jobConfigFile)
		Expect(err).NotTo(HaveOccurred())
		defer func() {
			if historyTable != "" {
				gpss.Glogger.Printf("drop history table %s\n", historyTable)
				_, err := testDB.Exec(utils.GenDropTableSQL(historyTable))
				Expect(err).NotTo(HaveOccurred())
			}
		}()

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0]).To(Equal(count))

		var histories []struct {
			BeginOffset int64
			EndOffset   int64
			Stream      string
			SuperStream string
		}

		err = testDB.Select(&histories, fmt.Sprintf("SELECT beginoffset,endoffset,stream,superstream FROM %s order by starttime", historyTable))
		Expect(err).NotTo(HaveOccurred())
		Expect(len(histories)).To(Equal(2))
		for i := 0; i < 2; i++ {
			history := histories[i]
			Expect(history.BeginOffset).To(Equal(int64(i * 20)))
			Expect(history.EndOffset).To(Equal(int64((i + 1) * 20)))
			Expect(history.Stream).To(Equal("test-stream"))
			Expect(history.SuperStream).To(Equal("test-stream"))
		}
	})

	It("simple rabbitmq stream test with strong consistency, restart after producing another batch messages", func() {
		count := 40
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_strong_consistency.yml")
		historyTable, err := getHistoryTable(jobConfigFile)
		Expect(err).NotTo(HaveOccurred())
		defer func() {
			if historyTable != "" {
				gpss.Glogger.Printf("drop history table %s\n", historyTable)
				_, err := testDB.Exec(utils.GenDropTableSQL(historyTable))
				Expect(err).NotTo(HaveOccurred())
			}
		}()

		jobName, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0]).To(Equal(count))

		var histories []struct {
			BeginOffset int64
			EndOffset   int64
			Stream      string
			SuperStream string
		}

		err = testDB.Select(&histories, fmt.Sprintf("SELECT beginoffset,endoffset,stream,superstream FROM %s order by starttime", historyTable))
		Expect(err).NotTo(HaveOccurred())
		Expect(len(histories)).To(Equal(2))
		for i := 0; i < 2; i++ {
			history := histories[i]
			Expect(history.BeginOffset).To(Equal(int64(i * 20)))
			Expect(history.EndOffset).To(Equal(int64((i + 1) * 20)))
			Expect(history.Stream).To(Equal("test-stream"))
			Expect(history.SuperStream).To(Equal("test-stream"))
		}

		// produce another 31
		count = 31
		gpss.Glogger.Infof("produce another %d messages", count)
		err = testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		// restart job

		gpss.Glogger.Infof("restart job")
		flags := testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, jobName)
		flags = testutil.WithQeof(flags)
		output, err = testutil.RunCliStart(ctx, flags)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		flags = testutil.WithArgument(testutil.EmptyFlag(), jobName)
		output, err = testutil.RunCliWait(ctx, flags)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result = make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0]).To(Equal(71))
	})

	It("simple rabbitmq stream test with strong consistency, fallback to earliest", func() {
		count := 40
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_strong_consistency_fallback_to_earliest.yml")
		historyTable, err := getHistoryTable(jobConfigFile)
		Expect(err).NotTo(HaveOccurred())
		defer func() {
			if historyTable != "" {
				gpss.Glogger.Printf("drop history table %s\n", historyTable)
				_, err := testDB.Exec(utils.GenDropTableSQL(historyTable))
				Expect(err).NotTo(HaveOccurred())
			}
		}()

		jobName, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)

		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0]).To(Equal(count))

		// delete stream
		fmt.Println("start to delete test stream")
		err = testutil.RabbitMQDeleteStream(streamEnvironment, stream)
		Expect(err).NotTo(HaveOccurred())
		fmt.Println("delete test stream success")

		// recreate stream
		fmt.Println("start to create test stream")
		err = testutil.RabbitMQCreateStream(streamEnvironment, stream)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test stream success")

		// clear target table
		_, err = testDB.Exec(fmt.Sprintf("delete from %s", table))
		Expect(err).NotTo(HaveOccurred())

		// now history table stores last offset 41

		// produce messages
		count = 31
		err = testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		// restart job
		gpss.Glogger.Infof("restart job")
		flags := testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, jobName)
		flags = testutil.WithQeof(flags)
		output, err = testutil.RunCliStart(ctx, flags)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		flags = testutil.WithArgument(testutil.EmptyFlag(), jobName)
		output, err = testutil.RunCliWait(ctx, flags)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result = make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0]).To(Equal(count))
	})

	It("simple rabbitmq stream test with strong consistency, fallback to latest", func() {
		count := 40
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_strong_consistency_fallback_to_latest.yml")
		historyTable, err := getHistoryTable(jobConfigFile)
		Expect(err).NotTo(HaveOccurred())
		defer func() {
			if historyTable != "" {
				gpss.Glogger.Printf("drop history table %s\n", historyTable)
				_, err := testDB.Exec(utils.GenDropTableSQL(historyTable))
				Expect(err).NotTo(HaveOccurred())
			}
		}()

		jobName, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0]).To(Equal(count))

		// delete stream
		fmt.Println("start to delete test stream")
		err = testutil.RabbitMQDeleteStream(streamEnvironment, stream)
		Expect(err).NotTo(HaveOccurred())
		fmt.Println("delete test stream success")

		// recreate stream
		fmt.Println("start to create test stream")
		err = testutil.RabbitMQCreateStream(streamEnvironment, stream)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test stream success")

		// clear target table
		_, err = testDB.Exec(fmt.Sprintf("delete from %s", table))
		Expect(err).NotTo(HaveOccurred())

		// now history table stores last offset 41

		// produce messages
		count = 31
		err = testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		// restart job
		gpss.Glogger.Infof("restart job")
		flags := testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, jobName)
		flags = testutil.WithQeof(flags)
		output, err = testutil.RunCliStart(ctx, flags)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		flags = testutil.WithArgument(testutil.EmptyFlag(), jobName)
		output, err = testutil.RunCliWait(ctx, flags)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result = make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		// there should be 0 records
		Expect(result[0]).To(Equal(0))
	})

	It("simple rabbitmq stream test with strong consistency, offset gap error", func() {
		count := 40
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_strong_consistency.yml")
		historyTable, err := getHistoryTable(jobConfigFile)
		Expect(err).NotTo(HaveOccurred())
		defer func() {
			if historyTable != "" {
				gpss.Glogger.Printf("drop history table %s\n", historyTable)
				_, err := testDB.Exec(utils.GenDropTableSQL(historyTable))
				Expect(err).NotTo(HaveOccurred())
			}
		}()

		jobName, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)

		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := make([]int, 0)
		err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0]).To(Equal(count))

		// delete stream
		fmt.Println("start to delete test stream")
		err = testutil.RabbitMQDeleteStream(streamEnvironment, stream)
		Expect(err).NotTo(HaveOccurred())
		fmt.Println("delete test stream success")

		// recreate stream
		fmt.Println("start to create test stream")
		err = testutil.RabbitMQCreateStream(streamEnvironment, stream)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test stream success")

		// clear target table
		_, err = testDB.Exec(fmt.Sprintf("delete from %s", table))
		Expect(err).NotTo(HaveOccurred())

		// produce messages
		count = 31
		err = testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		gpss.Glogger.Infof("restart job")
		flags := testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, jobName)
		flags = testutil.WithQeof(flags)
		output, err = testutil.RunCliStart(ctx, flags)
		gpss.Glogger.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("offset gap detected"))
	})

	It("simple rabbitmq stream test with multi outputs", func() {
		table2 := "tbl_rabbitmq_stream_test2"
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_stream_test2;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_stream_test2(id INT, name TEXT, mobile TEXT);")
		count := 40
		err := testutil.RabbitMQProduceCSVToStream(streamEnvironment, stream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_stream_multi_outputs.yml")
		historyTables, err := getHistoryTables(jobConfigFile)
		Expect(err).NotTo(HaveOccurred())
		log.Printf("history tables:%v", historyTables)
		defer func() {
			for _, historyTable := range historyTables {
				log.Printf("drop history table %s\n", historyTable)
				_, err := testDB.Exec(utils.GenDropTableSQL(historyTable))
				Expect(err).NotTo(HaveOccurred())
			}
		}()

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		for _, table := range []string{table, table2} {
			result := make([]int, 0)
			err = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
			Expect(err).NotTo(HaveOccurred())
			Expect(result[0]).To(Equal(count))

			var histories []struct {
				BeginOffset int64
				EndOffset   int64
				Stream      string
				SuperStream string
			}
			err = testDB.Select(&histories, fmt.Sprintf("SELECT beginoffset,endoffset,stream,superstream FROM %s order by starttime", historyTables[db.GetQuotedSchemaTable("public", table)]))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(histories)).To(Equal(2))
			for i := 0; i < 2; i++ {
				history := histories[i]
				Expect(history.BeginOffset).To(Equal(int64(i * 20)))
				Expect(history.EndOffset).To(Equal(int64((i + 1) * 20)))
				Expect(history.Stream).To(Equal("test-stream"))
				Expect(history.SuperStream).To(Equal("test-stream"))
			}
		}
	})
})
