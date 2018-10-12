package end2end

import (
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
)

var _ = Describe("kafka loader stops after receiving Ctrl+C", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		dropHistoryTables(testdbConn.Connection())
	})

	It("kafka loader exits after receiving Ctrl+C", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("simple_correct_2_parts.yml")
		config := ParseConfig(configFile)

		partitions := 2
		message := "test string"
		//write message to each partition
		for i := 0; i < partitions; i++ {
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		process, _, buf := kafkaLoader(configFile)
		//send SIGINT
		process.Signal(syscall.SIGINT)

		c := make(chan int)
		var state *os.ProcessState

		go func() {
			state, _ = process.Wait()
			c <- 0
		}()
		select {
		case <-c:
			output := buf.String()
			gplog.Debug(output)
			Expect(state).ToNot(BeNil())
			Expect(state.Exited()).To(BeTrue())
			Expect(state.Success()).To(BeTrue())
			Expect(strings.Contains(output, "Operation is interrupted by user, exit")).To(BeTrue())
		case <-time.After(time.Second * 3):
			process.Kill()
			Fail("timeout")
		}
	})
	It("kafka loader exits after receiving Ctrl+C even the topic is not exist", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("end2end_test_not_exist_topic.yml")

		process, _, buf := kafkaLoader(configFile)
		//send SIGINT
		time.Sleep(time.Second * 3)
		process.Signal(syscall.SIGINT)

		c := make(chan int)
		var state *os.ProcessState

		go func() {
			state, _ = process.Wait()
			c <- 0
		}()
		select {
		case <-c:
			output := buf.String()
			Expect(state).ToNot(BeNil())
			Expect(state.Exited()).To(BeTrue())
			//Reader exit at gplog.Fatal()
			Expect(state.Success()).To(BeFalse())
			Expect(strings.Contains(output, "Topic not_exist_topic does not exist, Waiting....")).To(BeTrue())
			Expect(strings.Contains(output, "Failed to get earlist offsets")).To(BeTrue())
			Expect(strings.Contains(output, "Operation is interrupted by user, exit")).To(BeTrue())
		case <-time.After(time.Second * 3):
			process.Kill()
			Fail("timeout")
		}
	})
})
