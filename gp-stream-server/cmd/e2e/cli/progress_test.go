package cli_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	amqp "github.com/rabbitmq/amqp091-go"

	. "github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var (
	amqpConnection    *amqp.Connection
	streamEnvironment *stream.Environment
	queue             = "test-queue"
	streamName        = "test-stream"
)

func kafkaProgressChecker(ctx context.Context, enablePartition bool) {
	testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

	configFile := getConfigPath("simple_correct_2_parts.yml")
	id := "simple_correct_2_parts"
	configData, err := os.ReadFile(configFile)
	Expect(err).To(BeNil())
	jc, err := parse.OmniParseToJobConfig(configData)
	Expect(err).To(BeNil())
	Expect(jc.ForeignSourceKafka).NotTo(BeNil())
	source := &jc.ForeignSourceKafka.Source

	lines := 1000
	messages := make([]string, lines)
	for i := 0; i < lines; i++ {
		messages[i] = fmt.Sprintf("msg%d", i)
	}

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
		// wait one iteration of data loading finished or break loop when timeout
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
					Expect(last == record.BeginOffset).To(BeTrue())
				} else {
					begin[record.PartitionID] = record.BeginOffset
				}
				progress[record.PartitionID] = record.EndOffset
				//break when received all progress info in this iteration
				if (progress[0]-begin[0]) == int64(lines) &&
					(progress[1]-begin[1]) == int64(lines) {
					break
				}
				if (progress[0]-begin[0]) > int64(lines) ||
					(progress[1]-begin[1]) > int64(lines) {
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
				if totalMsgNum == 2*int64(lines) {
					break
				}
				if totalMsgNum > 2*int64(lines) {
					Fail("Unexpected data. Please check data leak from previous tests.")
				}
			}
		}
	}

	TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
	WriteToTopic(messages, source.Brokers, source.Topic, 0, 0, false)
	WriteToTopic(messages, source.Brokers, source.Topic, 1, 0, false)

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	checkProgress(ctx, lines*4, lines*2)

	cmdFlags = EmptyFlag()
	cmdFlags = WithArgument(cmdFlags, id)
	_, err = RunCliStop(ctx, cmdFlags)
	Expect(err).To(BeNil())
	Expect(cmd.Wait()).Should(Succeed())
}

func rabbitmqProgressChecker(ctx context.Context, enablePartition bool, sourceType string) {
	var configFile, id string
	lines := 1000

	switch sourceType {
	case "stream":
		{
			configFile = getConfigPath("end2end_rabbitmq_stream_simple_correct_csv.yml")
			id = "end2end_rabbitmq_stream_simple_correct_csv"
			testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_rabbitmq_stream_test(id INT, name TEXT, mobile TEXT);")
		}
	case "queue":
		{
			configFile = getConfigPath("end2end_rabbitmq_queue_simple_correct_csv.yml")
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

	Prepare := func(fileName string) (*kafkaconfig.ConfigKafkaSource, string) {
		configFile := getConfigPath(fileName)
		configData, err := os.ReadFile(configFile)
		Expect(err).To(BeNil())
		jc, err := parse.OmniParseToJobConfig(configData)
		Expect(err).To(BeNil())
		Expect(jc.ForeignSourceKafka).NotTo(BeNil())
		source := &jc.ForeignSourceKafka.Source
		return source, configFile
	}

	StreamLoad := func(fileName string) error {
		cmdFlags := EmptyFlag()
		cmdFlags = WithArgument(cmdFlags, fileName)
		_, err := RunCliLoad(ctx, cmdFlags)
		return err
	}

	StreamStop := func(JobId string) error {
		cmdFlags := EmptyFlag()
		cmdFlags = WithArgument(cmdFlags, JobId)
		_, err := RunCliStop(ctx, cmdFlags)
		return err
	}

	Progress := func(JobId string) *exec.Cmd {
		cmd := exec.Command(GpsscliProgramForTest, "progress", JobId)
		return cmd
	}

	StreamSubmit := func(fileName string) error {
		_, err := RunCliSubmit(ctx, WithArgument(EmptyFlag(), fileName))
		return err
	}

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

	It("gpsscli load multiple batches, print progress on the fly", func() {
		kafkaProgressChecker(ctx, true)
	})

	It("gpsscli load multiple batches, print progress on the fly without partition info", func() {
		kafkaProgressChecker(ctx, false)
	})

	It("multiple progress commands of the same job, should get same output", func() {
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		source, configFile := Prepare("simple_correct_2_parts.yml")
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})

		lines := 1000
		messages := make([]string, lines)
		for i := 0; i < lines; i++ {
			messages[i] = fmt.Sprintf("msg%d", i)
		}

		err := StreamLoad(configFile)
		Expect(err).To(BeNil())
		id := "simple_correct_2_parts"

		// Start two progress command of the same job
		cmd1, pipe1, err := StreamProgress(id, true)
		Expect(err).To(BeNil())
		cmd2, pipe2, err := StreamProgress(id, true)
		Expect(err).To(BeNil())

		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0, false)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, 0, false)

		// Wait for gpss load data
		time.Sleep(time.Second)

		buf1 := make([]byte, 1024)
		buf2 := make([]byte, 1024)
		n1, err := pipe1.Read(buf1)
		Expect(err).To(BeNil())
		n2, err := pipe2.Read(buf2)
		Expect(err).To(BeNil())
		Expect(n1).To(Equal(n2))
		output1 := string(buf1[:n1])
		output2 := string(buf2[:n2])

		// Read output before stopping job to prevent last job status line
		Expect(output1).To(Equal(output2))

		err = StreamStop(id)
		Expect(err).To(BeNil())
		Expect(cmd1.Wait()).Should(Succeed())
		Expect(cmd2.Wait()).Should(Succeed())
	})

	It("Error limit reached during progress, print error", func() {
		// Create table with int type
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_int(c1 INT);")

		source, configFile := Prepare("simple_correct_int.yml")
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		err := StreamLoad(configFile)
		Expect(err).To(BeNil())
		id := "simple_correct_int"
		defer func() {
			err := StreamStop(id)
			Expect(err).NotTo(BeNil())
			exitErr, ok := err.(*exec.ExitError)
			Expect(ok).To(BeTrue())
			// exit code is jobError
			Expect(exitErr.ExitCode()).To(Equal(3))
		}()

		cmd := Progress(id)
		Expect(cmd.Start()).Should(Succeed())

		lines := 1000
		messages := make([]string, lines)
		// load normal data
		for i := 0; i < lines; i++ {
			messages[i] = fmt.Sprintf("%d", i)
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0, false)

		// trigger error limit
		for i := 0; i < lines; i++ {
			messages[i] = "msg"
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0, false)
		Expect(cmd.Wait()).Should(Succeed())
		got, _ := WaitJob(ctx, id)
		Expect(strings.ToLower(string(got))).To(ContainSubstring(`segment reject limit reached`))
	})

	It("Kill progress command during loading, job should proceed", func() {
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		source, configFile := Prepare("simple_correct.yml")
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		baseoffset := GetPartitionOffset(source.Brokers, source.Topic, 0)
		WriteToTopic([]string{"msg"}, source.Brokers, source.Topic, 0, 0, false)

		err := StreamLoad(configFile)
		Expect(err).To(BeNil())
		id := "simple_correct"

		cmd, _, err := StreamProgress(id, true)
		Expect(err).To(BeNil())
		time.Sleep(time.Second)
		Expect(cmd.Process.Kill()).Should(Succeed())
		err = cmd.Wait()
		Expect(err).ShouldNot(Succeed())
		// Progress command is killed
		Expect(err.Error()).To(ContainSubstring("signal: killed"))

		// Continue to produce message
		WriteToTopic([]string{"msg"}, source.Brokers, source.Topic, 0, 0, false)
		err = WaitForKafkaPartitionEOF(id, 0, baseoffset+2)
		Expect(err).To(BeNil())

		err = StreamStop(id)
		Expect(err).To(Succeed())

		// Check all messages are loaded
		result := make([]int, 0)
		_ = testDB.Select(&result, "SELECT COUNT(*) from tbl_1_column_text;")
		Expect(result[0]).To(Equal(2))
	})

	It("Progress should not hang when job is not started yet", func() {
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("simple_correct.yml")
		//submit a job
		jobID := "simple_correct"
		Expect(StreamSubmit(configFile)).To(BeNil())
		cmd, _, err := StreamProgress(jobID, true)
		Expect(err).To(BeNil())
		err = cmd.Wait()
		exitErr, ok := err.(*exec.ExitError)
		Expect(ok).To(BeTrue())

		// gpsscli command exit code is internalError
		Expect(exitErr.ExitCode()).To(Equal(1))
		// Check no message is loaded
		result := make([]int, 0)
		err = testDB.Select(&result, "SELECT COUNT(*) from tbl_1_column_text;")
		Expect(err).To(Succeed())
		Expect(result[0]).To(Equal(0))
	})

	It("progress command shouldn't block other job submission", func() {
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		source, configFile := Prepare("simple_correct_2_parts.yml")
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})

		lines := 1000
		messages := make([]string, lines)
		for i := 0; i < lines; i++ {
			messages[i] = fmt.Sprintf("msg%d", i)
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, 0, false)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, 0, false)

		err := StreamLoad(configFile)
		Expect(err).To(BeNil())
		id1 := "simple_correct_2_parts"

		cmd, _, err := StreamProgress(id1, true)
		Expect(err).To(BeNil())

		// Submit new job and not stop
		err = StreamSubmit(configFile)
		Expect(err).NotTo(BeNil())

		err = StreamStop(id1)
		Expect(err).To(BeNil())
		Expect(cmd.Wait()).Should(Succeed())
	})
})
