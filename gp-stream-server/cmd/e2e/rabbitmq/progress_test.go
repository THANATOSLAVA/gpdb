package rabbitmq_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	. "github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var (
	queue      = "test-queue"
	streamName = "test-stream"
)

func rabbitmqProgressChecker(ctx context.Context, enablePartition bool, sourceType string) {
	var configFile, id string
	lines := 1000

	switch sourceType {
	case "stream":
		{
			configFile = testutil.GetTestDataPath("end2end_rabbitmq_stream_simple_correct_csv.yml")
			id = "end2end_rabbitmq_stream_simple_correct_csv"
			testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_stream_test(id INT, name TEXT, mobile TEXT);")
		}
	case "queue":
		{
			configFile = testutil.GetTestDataPath("end2end_rabbitmq_queue_simple_correct_csv.yml")
			id = "end2end_rabbitmq_queue_simple_correct_csv"
			testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_queue_test(id INT, name TEXT, mobile TEXT);")
			lines = 20 // Since queue has no absolute offset, only one batch for test.
		}
	}
	configData, err := os.ReadFile(configFile)
	Expect(err).To(BeNil())
	_, err = parse.OmniParseToJobConfig(configData)
	Expect(err).To(BeNil())

	cmdFlags := EmptyFlag()
	cmdFlags = WithArgument(cmdFlags, configFile)
	_, err = RunCliLoad(ctx, cmdFlags)
	Expect(err).To(BeNil())

	cmd, pipe, _ := StreamProgress(id, enablePartition)
	reader := bufio.NewReader(pipe)

	_, _ = reader.ReadString('\n')
	cliOutput := make(chan string, 10)
	go func() {
		for {
			line, err := reader.ReadString('\n')
			if err == io.EOF {
				break
			}
			cliOutput <- line
		}
		close(cliOutput)
	}()

	checkProgress := func(ctx context.Context, totalLines int, partitionLines int) {
		progress := make(map[int32]int64)
		begin := make(map[int32]int64)
		var totalMsgNum int64 //used by non partition
		// Collect progress report and check if they are legal
		//wait one iteration of data loading finished or break loop when timeout
		for {
			var line string
			select {
			case line = <-cliOutput:
			case <-ctx.Done():
				Fail("Loading job hangs up")
			}

			line = strings.TrimSuffix(line, "\n")

			if enablePartition {
				record := common.NewKafkaProgressRecord(line)
				Expect(record).NotTo(BeNil())
				Expect(record.BeginOffset < record.EndOffset).To(BeTrue())
				if last, ok := progress[record.PartitionID]; ok {
					Expect(last == record.BeginOffset-1).To(BeTrue())
				} else {
					begin[record.PartitionID] = record.BeginOffset
				}
				progress[record.PartitionID] = record.EndOffset
				number := progress[0] - begin[0]
				//break when received all progress info in this iteration
				if number == int64(partitionLines-1) {
					break
				}
				if number > int64(partitionLines-1) {
					Fail("Unexpected data. Please check data leak from previous tests.")
				}
			} else {
				record := common.NewProgressRecordWithoutPartition(line)
				Expect(record.MsgSize).Should(BeNumerically(">", 0))
				Expect(record.MsgNum).Should(BeNumerically(">", 0))
				Expect(record.EndTime.After(record.StartTime)).To(Equal(true))
				Expect(record.InsertedRecords + record.RejectedRecords).To(Equal(record.MsgNum))
				totalMsgNum += record.MsgNum
				//break when received all progress info in this iteration
				if totalMsgNum == int64(totalLines) {
					break
				}
				if totalMsgNum > int64(totalLines) {
					Fail("Unexpected data. Please check data leak from previous tests.")
				}
			}
		}
	}
	switch sourceType {
	case "stream":
		{
			err := RabbitMQProduceCSVToStream(streamEnvironment, streamName, lines)
			Expect(err).ShouldNot(HaveOccurred())
		}
	case "queue":
		{
			err = RabbitMQProduceCSVToQueue(amqpConnection, queue, lines)
			Expect(err).To(BeNil())
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	checkProgress(ctx, lines, lines)

	cmdFlags = EmptyFlag()
	cmdFlags = WithArgument(cmdFlags, id)
	_, err = RunCliStop(ctx, cmdFlags)
	Expect(err).To(BeNil())
	Expect(cmd.Wait()).Should(Succeed())
}

var _ = Describe("gpsscli progress end to end integration tests", func() {
	var ctx context.Context
	var cancelFunc context.CancelFunc
	BeforeEach(func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 3*time.Minute)
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_1_column_int;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_2_column_int_int;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_queue_test;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_rabbitmq_stream_test;")
		DropKafkaHistoryTables(testDB)
	})

	AfterEach(func() {
		stopAllJobs(ctx)
		removeAllJobs(ctx)
		if amqpConnection != nil {
			err := RabbitMQDeleteQueue(amqpConnection, queue)
			Expect(err).NotTo(HaveOccurred())
			_ = amqpConnection.Close()
			amqpConnection = nil
		}
		if streamEnvironment != nil {
			err := RabbitMQDeleteStream(streamEnvironment, streamName)
			Expect(err).NotTo(HaveOccurred())
			_ = streamEnvironment.Close()
			streamEnvironment = nil
		}
		cancelFunc()
	})

	PrepareStream := func() {
		var err error
		env, err := stream.NewEnvironment(
			stream.NewEnvironmentOptions().SetUris([]string{"rabbitmq-stream://gpadmin:changeme@localhost:5552/vhost_gpss"}))
		Expect(err).ShouldNot(HaveOccurred())
		streamEnvironment = env

		fmt.Println("start to create test stream")
		err = RabbitMQCreateStream(streamEnvironment, streamName)
		Expect(err).ShouldNot(HaveOccurred())
		fmt.Println("create test stream success")
	}

	PrepareQueue := func() {
		conn, err := amqp.Dial("amqp://gpadmin:changeme@localhost:5672/vhost_gpss")
		Expect(err).ShouldNot(HaveOccurred())
		amqpConnection = conn

		err = RabbitMQCreateQueue(amqpConnection, queue)
		Expect(err).ShouldNot(HaveOccurred())
	}

	It("gpsscli load rabbitmq stream source with partition", func() {
		PrepareStream()
		rabbitmqProgressChecker(ctx, true, "stream")
	})

	It("gpsscli load rabbitmq stream source", func() {
		PrepareStream()
		rabbitmqProgressChecker(ctx, false, "stream")
	})

	It("gpsscli load rabbitmq queue source with partition", func() {
		PrepareQueue()
		rabbitmqProgressChecker(ctx, true, "queue")
	})

	It("gpsscli load rabbitmq queue source", func() {
		PrepareQueue()
		rabbitmqProgressChecker(ctx, false, "queue")
	})
})
