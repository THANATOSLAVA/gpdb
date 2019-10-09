package end2end

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/kafkaload"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka end to end integration tests", func() {
	BeforeEach(func() {
		gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_int;")
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_2_column_int_int;")
		DropHistoryTables(TestdbConn)
	})

	progressChecker := func(enablePartition bool) {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct_2_parts.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})

		lines := 1000
		messages := make([]string, lines)
		for i := 0; i < lines; i++ {
			messages[i] = fmt.Sprintf("msg%d", i)
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, kafka.OffsetBeginning)

		ctrl := Loader.KafkaLoader(configFile)
		id := ctrl.JobID()

		cmd, pipe := KafkaProgress(id, enablePartition)
		reader := bufio.NewReader(pipe)

		reader.ReadString('\n')
		cliOutput := make(chan string)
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
		checkProgress := func(totalLines int) {
			progress := make(map[int32]int64)
			begin := make(map[int32]int64)
			var totalMsgNum int64 //used by non partition
			// Collect progress report and check if they are legal
			waitCount := 0
			eof := false
			for waitCount < 3 && !eof {
				var line string
				select {
				case line = <-cliOutput:

				// Return after 500ms if no more progress info.
				case <-time.After(time.Millisecond * 500):
					result := make([]int, 0)
					TestdbConn.Select(&result, "SELECT COUNT(*) from tbl_1_column_text;")
					//if have load all data into gpdb,then break. Else wait once more until 3 times.
					if result[0] == totalLines {
						eof = true
					}
					waitCount++
					continue
				}

				// Return if job finished
				if strings.HasPrefix(line, "Job stopped at ") {
					Expect(line).To(ContainSubstring("normally"))
					break
				}
				line = strings.TrimSuffix(line, "\n")
				gplog.Debug("progress line:%s", line)
				if enablePartition {
					record := kafkaload.NewKafkaProgressRecord(line)
					Expect(record).NotTo(BeNil())
					Expect(record.BeginOffset < record.EndOffset).To(BeTrue())
					if last, ok := progress[record.PartitionID]; ok {
						Expect(last == record.BeginOffset).To(BeTrue())
					} else {
						begin[record.PartitionID] = record.BeginOffset
					}
					progress[record.PartitionID] = record.EndOffset
				} else {
					record := kafkaload.NewProgressRecordWithoutPartition(line)
					Expect(record.MsgSize).Should(BeNumerically(">", 0))
					Expect(record.MsgNum).Should(BeNumerically(">", 0))
					Expect(record.EndTime.After(record.StartTime)).To(Equal(true))
					Expect(record.InsertedRecords + record.RejectedRecords).To(Equal(record.MsgNum))
					totalMsgNum += record.MsgNum
				}
			}
			if waitCount == 3 && !eof {
				Fail("Loading job hangs up")
			}
			if enablePartition {
				Expect(progress[0] - begin[0]).To(Equal(int64(lines)))
				Expect(progress[1] - begin[1]).To(Equal(int64(lines)))
			} else {
				Expect(totalMsgNum).To(Equal(2 * int64(lines)))
			}
		}
		checkProgress(lines * 2)

		// Write more messages when job is running, expect more progress report
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, kafka.OffsetBeginning)
		checkProgress(lines * 4)

		_, err := ctrl.Wait()
		Expect(err).To(BeNil())
		cmd.Wait()
	}
	It("gpkafka load multiple batches, print progress on the fly", func() {
		progressChecker(true)
	})
	It("gpkafka load multiple batches, print progress on the fly without partition info", func() {
		progressChecker(false)
	})

	It("progress command shouldn't block other job submission", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct_2_parts.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})

		lines := 1000
		messages := make([]string, lines)
		for i := 0; i < lines; i++ {
			messages[i] = fmt.Sprintf("msg%d", i)
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, kafka.OffsetBeginning)

		ctrl1 := Loader.KafkaLoader(configFile)
		id1 := ctrl1.JobID()

		cmd, _ := KafkaProgress(id1, true)

		// Submit new job and not stop
		_, id2, _ := KafkaSubmit(configFile)
		Expect(id1).NotTo(Equal(id2))

		_, err := ctrl1.Wait()
		Expect(err).To(BeNil())
		cmd.Wait()
	})

	It("multiple progress commands of the same job, should get same output", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct_2_parts.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})

		lines := 1000
		messages := make([]string, lines)
		for i := 0; i < lines; i++ {
			messages[i] = fmt.Sprintf("msg%d", i)
		}

		ctrl := Loader.KafkaLoader(configFile)
		id := ctrl.JobID()

		// Start two progress command of the same job
		cmd1, pipe1 := KafkaProgress(id, true)
		cmd2, pipe2 := KafkaProgress(id, true)

		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		WriteToTopic(messages, source.Brokers, source.Topic, 1, kafka.OffsetBeginning)

		// Wait for gpkafka load data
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

		_, err = ctrl.Wait()
		Expect(err).To(BeNil())
		cmd1.Wait()
		cmd2.Wait()
	})

	It("Error limit reached during progress, print error", func() {
		// Create table with int type
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_int(c1 INT);")

		configFile := GetConfigPath("simple_correct_int.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		ctrl := Loader.KafkaLoader(configFile)
		defer ctrl.Wait()
		id := ctrl.JobID()
		cmd := exec.Command(GetCliPath(), "progress", id)
		// Capture stdout
		var b bytes.Buffer
		cmd.Stdout = &b
		cmd.Start()

		lines := 1000
		messages := make([]string, lines)
		// load normal data
		for i := 0; i < lines; i++ {
			messages[i] = fmt.Sprintf("%d", i)
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)

		// trigger error limit
		for i := 0; i < lines; i++ {
			messages[i] = "msg"
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		cmd.Wait()
		msg := b.String()
		Expect(strings.ToLower(msg)).To(ContainSubstring(`segment reject limit reached`))
	})

	It("Kill progress command during loading, job should proceed", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		baseoffset := GetPartitionOffset(source.Brokers, source.Topic, 0)
		WriteToTopic([]string{"msg"}, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)

		ctrl := Loader.KafkaLoader(configFile)
		id := ctrl.JobID()

		cmd, _ := KafkaProgress(id, true)
		time.Sleep(time.Second)
		cmd.Process.Kill()
		cmd.Wait()

		// Progress command killed, continue to produce message
		WriteToTopic([]string{"msg"}, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		WaitForKafkaPartitionEOF(ctrl.JobID(), 0, baseoffset+2)

		ctrl.Wait()

		// Check all messages are loaded
		result := make([]int, 0)
		TestdbConn.Select(&result, "SELECT COUNT(*) from tbl_1_column_text;")
		Expect(result[0]).To(Equal(2))
	})

	It("Progress should not hang when job is not started yet", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		//submit a job
		_, jobID, _ := KafkaSubmit(configFile)
		cmd, _ := KafkaProgress(jobID, true)
		cmd.CombinedOutput()
		// Check all messages are loaded
		result := make([]int, 0)
		TestdbConn.Select(&result, "SELECT COUNT(*) from tbl_1_column_text;")
		Expect(result[0]).To(Equal(0))
	})

	progressCheckerWithError := func(numValidLines, numInvalidString int, threshold int, configName string, filterEnable bool) {
		// default gp_reject_percent_threshold is 300.
		// numInvalidString/(numValidLines+numInvalidString) compare with ERROR_LIMIT

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_2_column_int_int(c1 INT, c2 INT);")

		configFile := GetConfigPath(configName)
		config := ParseConfigForTest(configFile)

		messages := make([]string, 0)
		for i := 0; i < numValidLines; i++ {
			messages = append(messages, fmt.Sprintf("1, %d", i))
		}

		for i := 0; i < numInvalidString; i++ {
			messages = append(messages, fmt.Sprintf("1, '%d'", i))
		}

		KafkaWriteMessages(messages, config)

		ctrl := Loader.KafkaLoader(configFile)

		id := ctrl.JobID()

		cmd, pipe := KafkaProgress(id, false)
		reader := bufio.NewReader(pipe)

		reader.ReadString('\n')
		cliOutput := make(chan string)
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

		// TODO the codes here seem redundant with the above in the first description of this file.
		// this is a temporary fix for release pipe
		totalLines := len(messages)
		var totalMsgNum int64 //used by non partition
		// Collect progress report and check if they are legal
		waitCount := 0
		eof := false
		for waitCount < 10 && !eof {
			var line string
			select {
			case line = <-cliOutput:

			// Return after 500ms if no more progress info.
			case <-time.After(time.Millisecond * 500):
				result := make([]int, 0)
				TestdbConn.Select(&result, "SELECT COUNT(*) from tbl_2_column_int_int;")
				if result[0] >= threshold {
					eof = true
				} else {
					gplog.Debug("debug result %v", result[0])
				}
				waitCount++
				continue
			}

			// Return if job finished
			if strings.HasPrefix(line, "Job stopped at ") {
				Expect(line).To(ContainSubstring("normally"))
				break
			}
			line = strings.TrimSuffix(line, "\n")
			gplog.Debug("progress line:%s", line)
			if strings.Contains(line, "stopped with error at") {
				eof = true
				break
			}
			record := kafkaload.NewProgressRecordWithoutPartition(line)
			Expect(record.MsgSize).Should(BeNumerically(">", 0))
			Expect(record.MsgNum).Should(BeNumerically(">", 0))
			if filterEnable {
				Expect(record.InsertedRecords + record.RejectedRecords).Should(BeNumerically(">", 0))
			} else {
				Expect(record.InsertedRecords + record.RejectedRecords).To(Equal(record.MsgNum))
			}
			totalMsgNum += record.InsertedRecords

		}

		if waitCount == 10 && !eof {
			Fail("Loading job hangs up")
		}
		Expect(int(totalMsgNum)).Should(BeNumerically(">=", 0))
		Expect(int(totalMsgNum)).Should(BeNumerically("<", totalLines))
		_, err := ctrl.Wait()
		Expect(err).To(BeNil())
		cmd.Wait()
	}

	It("Progress testing with error limit small insert", func() {
		//batch1: 300 batch2: 33 then error limit reject
		progressCheckerWithError(300, 33, 300,
			"end2end_test_invalid_data_errorlimit_10_percent_for_progress.yml", false)
	})

	It("Progress testing with error limit medium insert", func() {
		//batch1: 350*3 batch2: 350*3  batch3: 900 valid with 150 invalid, then error limit reject
		progressCheckerWithError(3000, 330, 2100,
			"end2end_test_invalid_data_errorlimit_10_percent_for_progress.yml", false)
	})

	It("Progress testing with error limit small insert with filter enable", func() {
		//batch1: 300, filter 100-199,
		progressCheckerWithError(300, 33, 99,
			"end2end_test_invalid_data_errorlimit_10_percent_for_progress_withfilter.yml", true)
	})

})
