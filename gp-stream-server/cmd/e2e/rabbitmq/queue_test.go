package rabbitmq_test

import (
	"context"
	"fmt"
	"os"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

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
		tableSSL   = "tbl_rabbitmq_queue_ssl_test"
		queue      = "test-queue"
		queueSSL   = "test-queue-ssl"
	)

	BeforeEach(func() {
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		fmt.Println("start to create test queue")
		err = testutil.RabbitMQCreateQueue(amqpConnection, queue)
		Expect(err).ShouldNot(HaveOccurred())
		err = testutil.RabbitMQCreateQueue(tlsConnection, queueSSL)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test queue success")

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_queue_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_queue_test(id INT, name TEXT, mobile TEXT);")

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_queue_ssl_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_queue_ssl_test(id INT, name TEXT, mobile TEXT);")
	})

	AfterEach(func() {
		fmt.Println("start to delete test queue")
		err := testutil.RabbitMQDeleteQueue(amqpConnection, queue)
		Expect(err).To(BeNil())
		sslerr := testutil.RabbitMQDeleteQueue(tlsConnection, queueSSL)
		Expect(sslerr).To(BeNil())
		fmt.Println("delete test queue success")
		cancelFunc()
	})

	It("simple rabbitmq queue test", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(amqpConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_correct_csv.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))
	})
	It("running_duration rabbitmq queue test, should stop before sql finish", func() {
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_running_duration.yml")
		var jobName = "end2end_rabbitmq_queue_running_duration"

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
	It("simple rabbitmq queue start and try to truncate without stop job", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_correct_csv.yml")
		id := "simple_rabbitmq_queue_test"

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

	It("simple rabbitmq queue test with ALERT", func() {
		f, err := os.Create("/home/gpadmin/alert_test.sh")
		Expect(err).To(BeNil())
		str := `#! /bin/bash
echo $GPSSJOB_NAME becomes $GPSSJOB_STATUS because $GPSSJOB_DETAIL  >> /home/gpadmin/output.txt`
		_, err = f.WriteString(str)
		Expect(err).To(BeNil())
		err = f.Chmod(0777)
		Expect(err).To(BeNil())
		err = f.Close()
		Expect(err).To(BeNil())

		count := 100
		err = testutil.RabbitMQProduceCSVToQueue(amqpConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_correct_csv_alert.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))

		time.Sleep(5 * time.Second)
		content, err := os.ReadFile("/home/gpadmin/output.txt")
		if err != nil {
			fmt.Println(err)
		}
		strContent := string(content)
		Expect(string(strContent)).To(ContainSubstring(("becomes JobStatusSuccess because job finish successfully")))

		err = os.Remove("/home/gpadmin/alert_test.sh")
		Expect(err).To(BeNil())
		err = os.Remove("/home/gpadmin/output.txt")
		Expect(err).To(BeNil())
	})

	It("simple rabbitmq queue test with SSL", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(tlsConnection, queueSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_correct_csv_with_ssl.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", tableSSL))
		Expect(result[0]).To(Equal(count))
	})

	It("simple rabbitmq queue test with incomplete config", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(tlsConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_correct_csv_with_incomplete_config.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("certificate misconfiguration"))
	})

	It("simple rabbitmq queue test server name not exist", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(tlsConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_server_name_not_exist.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("ServerName does not exist"))
	})

	It("simple rabbitmq queue test key file and the certificate file are reversed", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(tlsConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_mistake_csv_with_ssl.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("loading certfile or keyfile failed"))
	})

	It("simple rabbitmq queue test username and password specified repeatedly", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(tlsConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_username_and_password_specified_repeatedly.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("Username and password do not need to be specified for SSL connection"))
	})

	It("queue load value with metadata", func() {
		count := 101
		ch, err := amqpConnection.Channel()
		Expect(err).NotTo(HaveOccurred())
		defer ch.Close()

		for i := 0; i < count; i++ {
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			err = ch.PublishWithContext(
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

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, queue text, correlation_id text);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_data_meta.yml")

		_, output, err := testutil.GpsscliLoad(ctx, configFile)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName      string `db:"item_name"`
			ItemAge       int64  `db:"item_age"`
			Queue         string `db:"queue"`
			CorrelationId string `db:"correlation_id"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(count))
		for i, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.ItemAge).To(Equal(int64(i)))
			Expect(r.Queue).To(Equal(queue))
			Expect(r.CorrelationId).To(Equal(fmt.Sprintf("correlationId-%d", i)))
		}
	})

	It("simple rabbitmq queue test,strong consistency", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToQueue(amqpConnection, queue, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_strong_consistency.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(output).To(ContainSubstring("consistency:strong is not supported for rabbitmq queue job"))
	})

	It("simple rabbitmq queue test,multi outputs", func() {
		count := 101
		ch, err := amqpConnection.Channel()
		Expect(err).NotTo(HaveOccurred())
		defer ch.Close()

		for i := 0; i < count; i++ {
			body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
			err = ch.PublishWithContext(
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

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint2;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, queue text, correlation_id text);")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint2(item_name text, item_age bigint, queue text, correlation_id text);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_queue_multi_outputs.yml")

		_, output, err := testutil.GpsscliLoad(ctx, configFile)
		Expect(err).To(BeNil(), string(output))

		for _, table := range []string{"tbl_text_int_bigint", "tbl_text_int_bigint2"} {
			var result []struct {
				ItemName      string `db:"item_name"`
				ItemAge       int64  `db:"item_age"`
				Queue         string `db:"queue"`
				CorrelationId string `db:"correlation_id"`
			}
			sql := fmt.Sprintf("SELECT * from %s order by item_age;", table)
			err = testDB.Select(&result, sql)
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(count))
			for i, r := range result {
				Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
				Expect(r.ItemAge).To(Equal(int64(i)))
				Expect(r.Queue).To(Equal(queue))
				Expect(r.CorrelationId).To(Equal(fmt.Sprintf("correlationId-%d", i)))
			}
		}
	})
})
