package rabbitmq_test

import (
	"context"
	"fmt"
	"log"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("SuperStreamTest", func() {
	var (
		ctx                       context.Context
		cancelFunc                context.CancelFunc
		table                     = "tbl_rabbitmq_super_stream_test"
		tableSSL                  = "tbl_rabbitmq_super_stream_ssl_test"
		superStream               = "test-super-stream"
		superStreamPartitionCount = 3
		superStreamSSL            = "test-super-stream-ssl"
	)
	BeforeEach(func() {
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		fmt.Println("start to create test super stream")
		err = testutil.RabbitMQCreateSuperStream(streamEnvironment, superStream, superStreamPartitionCount)
		Expect(err).ShouldNot(HaveOccurred())
		err = testutil.RabbitMQCreateSuperStream(streamTlsEnvironment, superStreamSSL, superStreamPartitionCount)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test super stream success")

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_super_stream_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_super_stream_test(id INT, name TEXT, mobile TEXT);")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_super_stream_ssl_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_super_stream_ssl_test(id INT, name TEXT, mobile TEXT);")
	})

	AfterEach(func() {
		fmt.Println("start to delete test super stream")
		err := testutil.RabbitMQDeleteSuperStream(streamEnvironment, superStream)
		Expect(err).NotTo(HaveOccurred())

		sslerr := testutil.RabbitMQDeleteSuperStream(streamTlsEnvironment, superStreamSSL)
		Expect(sslerr).NotTo(HaveOccurred())
		fmt.Println("delete test super stream success")
		stopAllJobs(ctx)
		removeAllJobs(ctx)
		cancelFunc()
		streamEnvironment.Close()
		streamTlsEnvironment.Close()
	})

	It("simple rabbitmq super stream test", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_simple_correct_csv.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))
	})
	It("simple rabbitqm super stream start and try to truncate without stop job", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_simple_correct_csv.yml")
		id := "simple_rabbitmq_super_stream_test"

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

	It("simple rabbitmq super stream test v3", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_simple_correct_csv_v3.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", table))
		Expect(result[0]).To(Equal(count))
	})

	It("simple rabbitmq super stream test with SSL", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToSuperStream(streamTlsEnvironment, superStreamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_simple_correct_csv_with_ssl.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).To(BeNil(), string(output))

		result := make([]int, 0)
		_ = testDB.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s", tableSSL))
		Expect(result[0]).To(Equal(count))
	})

	It("simple rabbitmq super stream test with incomplete config", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToSuperStream(streamTlsEnvironment, superStreamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_simple_correct_csv_with_incomplete_config.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("certificate misconfiguration"))
	})

	It("simple rabbitmq super stream test server name not exist", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToSuperStream(streamTlsEnvironment, superStreamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_server_name_not_exist.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("ServerName does not exist"))
	})

	It("simple rabbitmq super stream test key file and the certificate file are reversed", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToSuperStream(streamTlsEnvironment, superStreamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_simple_mistake_csv_with_ssl.yml")

		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("loading certfile or keyfile failed"))
	})

	It("simple rabbitmq super stream test username and password specified repeatedly", func() {
		count := 100
		err := testutil.RabbitMQProduceCSVToSuperStream(streamTlsEnvironment, superStreamSSL, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_username_and_password_specified_repeatedly.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("Username and password do not need to be specified for SSL connection"))
	})

	It("super stream load value with metadata", func() {
		count := 101
		err := testutil.RabbitMQProduceJsonToSuperStream(streamEnvironment, superStream, count, 0)
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, super_stream text, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_data_meta.yml")

		_, output, err := testutil.GpsscliLoad(ctx, configFile)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			SuperStream  string `db:"super_stream"`
			Partition    string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count))
		for i, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.ItemAge).To(Equal(int64(i)))
			Expect(r.SuperStream).To(Equal(superStream))

			partition := fmt.Sprintf("%s-%d", superStream, int(r.ItemAge)%superStreamPartitionCount)
			Expect(r.Partition).To(Equal(partition))
			Expect(r.StreamOffset).To(Equal(int64(i / superStreamPartitionCount)))
		}
	})

	It("super stream resume from stored offset", func() {
		count := 100
		err := testutil.RabbitMQProduceJsonToSuperStream(streamEnvironment, superStream, count, 0)
		Expect(err).NotTo(HaveOccurred())

		var (
			consumerName = "test-offset"
			end          = 9
		)
		// we make all partitions to commit consumed offset 9,
		// so we expect each partition to start consuming messages from offset 10 when restarted
		err = testutil.RabbitMQCommitOffsetsForSuperStream(streamEnvironment, consumerName, superStream, int64(end))
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, super_stream text, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_offset.yml")

		_, output, err := testutil.GpsscliLoad(ctx, configFile)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			SuperStream  string `db:"super_stream"`
			Partition    string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count - superStreamPartitionCount*(1+end)))

		start := (end + 1) * superStreamPartitionCount
		for _, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", start)))
			Expect(r.ItemAge).To(Equal(int64(start)))
			Expect(r.SuperStream).To(Equal(superStream))

			partition := fmt.Sprintf("%s-%d", superStream, int(r.ItemAge)%superStreamPartitionCount)
			Expect(r.Partition).To(Equal(partition))
			Expect(r.StreamOffset).To(Equal(int64(start / superStreamPartitionCount)))
			start++
		}
	})

	It("super stream resume from stored offset,but force-reset-earliest", func() {
		count := 100
		err := testutil.RabbitMQProduceJsonToSuperStream(streamEnvironment, superStream, count, 0)
		Expect(err).NotTo(HaveOccurred())

		consumerName := "test-offset"
		end := 9
		// we make all partitions to commit consumed offset 9,
		// so we expect each partition to start consuming messages from offset 10 when restarted
		err = testutil.RabbitMQCommitOffsetsForSuperStream(streamEnvironment, consumerName, superStream, int64(end))
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, super_stream text, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_offset.yml")

		var cmdArg = testutil.EmptyFlag()
		jobId := testutil.NewJobID()
		cmdArg = testutil.WithArgument(cmdArg, configFile)
		cmdArg = testutil.WithJobName(cmdArg, jobId)
		cmdArg = testutil.WithQeof(cmdArg)
		cmdArg = testutil.WithShow(cmdArg)
		cmdArg = testutil.WithForceResetEarliest(cmdArg)
		output, err := testutil.RunCliLoad(ctx, cmdArg)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			SuperStream  string `db:"super_stream"`
			Partition    string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count))

		for i, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.ItemAge).To(Equal(int64(i)))
			Expect(r.SuperStream).To(Equal(superStream))

			partition := fmt.Sprintf("%s-%d", superStream, int(r.ItemAge)%superStreamPartitionCount)
			Expect(r.Partition).To(Equal(partition))
			Expect(r.StreamOffset).To(Equal(int64(i / superStreamPartitionCount)))
		}
	})

	It("super stream resume from stored offset,but force-reset-latest", func() {
		count := 100
		err := testutil.RabbitMQProduceJsonToSuperStream(streamEnvironment, superStream, count, 0)
		Expect(err).NotTo(HaveOccurred())

		consumerName := "test-offset"
		end := 9
		// we make all partitions to commit consumed offset 9,
		// so we expect each partition to start consuming messages from offset 10 when restarted
		err = testutil.RabbitMQCommitOffsetsForSuperStream(streamEnvironment, consumerName, superStream, int64(end))
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, super_stream text, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_offset.yml")

		var cmdArg = testutil.EmptyFlag()
		jobId := testutil.NewJobID()
		cmdArg = testutil.WithArgument(cmdArg, configFile)
		cmdArg = testutil.WithJobName(cmdArg, jobId)
		cmdArg = testutil.WithQeof(cmdArg)
		cmdArg = testutil.WithShow(cmdArg)
		cmdArg = testutil.WithForceResetLatest(cmdArg)
		output, err := testutil.RunCliLoad(ctx, cmdArg)

		gpss.Glogger.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			SuperStream  string `db:"super_stream"`
			Partition    string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(0))
	})

	It("super stream start -> stop -> resume", func() {
		count := 50
		err := testutil.RabbitMQProduceJsonToSuperStream(streamEnvironment, superStream, count, 0)
		Expect(err).NotTo(HaveOccurred())

		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_text_int_bigint;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_text_int_bigint(item_name text, item_age bigint, super_stream text, stream text, stream_offset bigint);")
		configFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_offset.yml")

		// 2. submit and start
		var cmdArg = testutil.EmptyFlag()
		jobId := testutil.NewJobID()
		cmdArg = testutil.WithArgument(cmdArg, configFile)
		cmdArg = testutil.WithJobName(cmdArg, jobId)
		cmdArg = testutil.WithShow(cmdArg)
		go func() {
			defer GinkgoRecover()
			output, err := testutil.RunCliSubmit(ctx, cmdArg)
			gpss.Glogger.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			cmdArg = testutil.EmptyFlag()
			cmdArg = testutil.WithArgument(cmdArg, jobId)
			output, err = testutil.RunCliStart(ctx, cmdArg)
			Expect(err).To(BeNil(), string(output))
		}()

		time.Sleep(500 * time.Millisecond)

		// 3. stop it
		cmdArg = testutil.EmptyFlag()
		cmdArg = testutil.WithArgument(cmdArg, jobId)
		output, _ := testutil.RunCliStop(ctx, cmdArg)
		fmt.Println(string(output))
		_, err = testutil.WaitJob(ctx, jobId)
		Expect(err).NotTo(HaveOccurred())

		// 4. produce another 50 records
		err = testutil.RabbitMQProduceJsonToSuperStream(streamEnvironment, superStream, count, count)
		Expect(err).NotTo(HaveOccurred())

		// 5. resume job and wait completed
		cmdArg = testutil.EmptyFlag()
		cmdArg = testutil.WithArgument(cmdArg, jobId)
		cmdArg = testutil.WithQeof(cmdArg)
		output, err = testutil.RunCliStart(ctx, cmdArg)
		Expect(err).To(BeNil(), string(output))

		cmdArg = testutil.EmptyFlag()
		cmdArg = testutil.WithArgument(cmdArg, jobId)
		output, err = testutil.RunCliWait(ctx, cmdArg)
		Expect(err).To(BeNil(), string(output))

		var result []struct {
			ItemName     string `db:"item_name"`
			ItemAge      int64  `db:"item_age"`
			SuperStream  string `db:"super_stream"`
			Partition    string `db:"stream"`
			StreamOffset int64  `db:"stream_offset"`
		}
		err = testDB.Select(&result, "SELECT * from tbl_text_int_bigint order by item_age;")
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(count * 2))

		for i, r := range result {
			Expect(r.ItemName).To(Equal(fmt.Sprintf("item-%d", i)))
			Expect(r.ItemAge).To(Equal(int64(i)))
			Expect(r.SuperStream).To(Equal(superStream))

			partition := fmt.Sprintf("%s-%d", superStream, int(r.ItemAge)%superStreamPartitionCount)
			Expect(r.Partition).To(Equal(partition))
		}
	})

	It("simple rabbitmq super stream test with strong consistency", func() {
		count := 300
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_strong_consistency.yml")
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

		var histories []HistoryTableRow
		err = testDB.Select(&histories, fmt.Sprintf("SELECT beginoffset,endoffset,stream,superstream FROM %s order by starttime", historyTable))
		Expect(err).NotTo(HaveOccurred())
		err = validateHistoryTableRows(histories, superStream, superStreamPartitionCount, int64(count/superStreamPartitionCount))
		Expect(err).NotTo(HaveOccurred())
	})
	It("simple rabbitmq super stream test with strong consistency, restart after producing another batch messages", func() {
		count := 300
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_strong_consistency.yml")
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

		var histories []HistoryTableRow
		err = testDB.Select(&histories, fmt.Sprintf("SELECT beginoffset,endoffset,stream,superstream FROM %s order by starttime", historyTable))
		Expect(err).NotTo(HaveOccurred())
		err = validateHistoryTableRows(histories, superStream, superStreamPartitionCount, int64(count/superStreamPartitionCount))
		Expect(err).NotTo(HaveOccurred())

		// produce another 31
		count = 31
		gpss.Glogger.Infof("produce another %d messages", count)
		err = testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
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
		Expect(result[0]).To(Equal(331))
	})
	It("simple rabbitmq super stream test with strong consistency, fallback to earliest", func() {
		count := 300
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_strong_consistency_fallback_to_earliest.yml")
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
		fmt.Println("start to delete test super stream")
		err = testutil.RabbitMQDeleteSuperStream(streamEnvironment, superStream)
		Expect(err).NotTo(HaveOccurred())
		fmt.Println("delete test super stream success")

		// recreate stream
		fmt.Println("start to create test super stream")
		err = testutil.RabbitMQCreateSuperStream(streamEnvironment, superStream, superStreamPartitionCount)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test super stream success")

		// clear target table
		_, err = testDB.Exec(fmt.Sprintf("delete from %s", table))
		Expect(err).NotTo(HaveOccurred())

		// produce messages
		count = 60
		err = testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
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

	It("simple rabbitmq super stream test with strong consistency, fallback to latest", func() {
		count := 40
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_strong_consistency_fallback_to_latest.yml")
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
		fmt.Println("start to delete test super stream")
		err = testutil.RabbitMQDeleteSuperStream(streamEnvironment, superStream)
		Expect(err).NotTo(HaveOccurred())
		fmt.Println("delete test super stream success")

		// recreate stream
		fmt.Println("start to create test super stream")
		err = testutil.RabbitMQCreateSuperStream(streamEnvironment, superStream, superStreamPartitionCount)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test super stream success")

		// clear target table
		_, err = testDB.Exec(fmt.Sprintf("delete from %s", table))
		Expect(err).NotTo(HaveOccurred())

		// now history table stores last offset 41

		// produce messages
		count = 31
		err = testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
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

	It("simple rabbitmq super stream test with strong consistency, offset gap error", func() {
		count := 40
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_strong_consistency.yml")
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
		fmt.Println("start to delete test super stream")
		err = testutil.RabbitMQDeleteSuperStream(streamEnvironment, superStream)
		Expect(err).NotTo(HaveOccurred())
		fmt.Println("delete test super stream success")

		// recreate stream
		fmt.Println("start to create test super stream")
		err = testutil.RabbitMQCreateSuperStream(streamEnvironment, superStream, superStreamPartitionCount)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test super stream success")

		// clear target table
		_, err = testDB.Exec(fmt.Sprintf("delete from %s", table))
		Expect(err).NotTo(HaveOccurred())

		// produce messages
		count = 31
		err = testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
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

	It("simple rabbitmq super stream test with multi outputs", func() {
		table2 := "tbl_rabbitmq_super_stream_test2"
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_super_stream_test2;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_super_stream_test2(id INT, name TEXT, mobile TEXT);")
		count := 300
		err := testutil.RabbitMQProduceCSVToSuperStream(streamEnvironment, superStream, count)
		Expect(err).ShouldNot(HaveOccurred())

		jobConfigFile := testutil.GetTestDataPath("end2end_rabbitmq_super_stream_multi_outputs.yml")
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

			var histories []HistoryTableRow
			err = testDB.Select(&histories, fmt.Sprintf("SELECT beginoffset,endoffset,stream,superstream FROM %s order by starttime", historyTables[db.GetQuotedSchemaTable("public", table)]))
			Expect(err).NotTo(HaveOccurred())
			err = validateHistoryTableRows(histories, superStream, superStreamPartitionCount, int64(count/superStreamPartitionCount))
			Expect(err).NotTo(HaveOccurred())
		}
	})
})
