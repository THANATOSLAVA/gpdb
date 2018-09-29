package end2end

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	. "github.com/onsi/ginkgo"
)

var kafkaloaderPath = "../../gpkafka.test"
var testSeq = 0

func isPanicOutput(output []byte) bool {
	ok, _ := regexp.Match("(?m)^panic: ", output)
	return ok
}

func getExitCode(output []byte) int {
	reg, _ := regexp.Compile("kafkaload.ErrCode: [0-9]")
	str := reg.FindString(string(output))

	var code int
	fmt.Sscanf(str, "kafkaload.ErrCode: %d", &code)
	return code
}

func getKafkaLoaderLog(output string) string {
	reg, _ := regexp.Compile("kafkaload.ErrCode: [0-9]")
	index := reg.FindStringIndex(output)
	if len(index) > 0 {
		return output[:index[0]]
	}
	return ""
}

func kafkaloaderEndEOFVerbose(config string, verbose bool) (string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	covFile := getCoveragePath(fmt.Sprintf("kafka_cov_e2e_%d", testSeq))
	testSeq++
	var command *exec.Cmd
	if verbose {
		command = exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "-v", "--kafka-args", "--quit-at-eof", "--kafka-args", config, "-test.coverprofile", covFile)
	} else {
		command = exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "--quit-at-eof", "--kafka-args", config, "-test.coverprofile", covFile)
	}
	output, err := command.CombinedOutput()
	gplog.Debug(string(output))
	if isPanicOutput(output) {
		Fail("gpkafkaload panic")
	}
	if err != nil {
		gplog.Debug("gpkafkaload starts failed %v", err)
	}
	exitCode := getExitCode(output)
	if exitCode != 0 {
		err = fmt.Errorf("")
	}

	return string(output), err
}

func kafkaLoaderEndEOF(config string) (string, error) {
	return kafkaloaderEndEOFVerbose(config, false)
}

func kafkaLoaderDebug(config string, port string) (*os.Process, *os.ProcessState, *bytes.Buffer) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	covFile := getCoveragePath(fmt.Sprintf("kafka_cov_e2e_%d", testSeq))
	testSeq++
	command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "--debug-port",
		"--kafka-args", port, "--kafka-args", config, "-test.coverprofile", covFile)
	buf := &bytes.Buffer{}
	command.Stdout = buf
	err := command.Start()
	if err != nil {
		gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
		Fail("gpkafkaload failed")
	}

	// wait for gpkafka to create pid file
	pidFile := fmt.Sprintf("/tmp/gpkafka.%d", command.Process.Pid)
	for {
		_, err = os.Stat(pidFile)
		if err == nil {
			break
		} else {
			if os.IsNotExist(err) {
				time.Sleep(time.Second)
			} else {
				gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
				Fail("gpkafkaload failed")
			}
		}
	}

	return command.Process, command.ProcessState, buf
}

func kafkaLoader(config string) (*os.Process, *os.ProcessState, *bytes.Buffer) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	covFile := getCoveragePath(fmt.Sprintf("kafka_cov_e2e_%d", testSeq))
	testSeq++
	command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", config, "-test.coverprofile", covFile)
	buf := &bytes.Buffer{}
	command.Stdout = buf
	err := command.Start()
	if err != nil {
		gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
		Fail("gpkafkaload failed")
	}

	// wait for gpkafka to create pid file
	pidFile := fmt.Sprintf("/tmp/gpkafka.%d", command.Process.Pid)
	for {
		_, err = os.Stat(pidFile)
		if err == nil {
			break
		} else {
			if os.IsNotExist(err) {
				time.Sleep(time.Second)
			} else {
				gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
				Fail("gpkafkaload failed")
			}
		}
	}

	return command.Process, command.ProcessState, buf
}

func kafkaCheck(config string, mode string) (string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	covFile := getCoveragePath(fmt.Sprintf("kafka_cov_e2e_%d", testSeq))
	testSeq++
	command := exec.Command(kafkaloaderPath, "--kafka-args", "check",
		"--kafka-args", "--show-commit-history",
		"--kafka-args", mode,
		"--kafka-args", config,
		"-test.coverprofile", covFile)
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
		Fail("gpkafkaload failed")
	}
	return string(output), err
}

func writeToTopicWithKey(messages []string, keys []string, brokers string, topic string, partition int32, offset kafka.Offset) {
	p, err := kafka.NewProducer(&kafka.ConfigMap{"bootstrap.servers": brokers})
	if err != nil {
		Fail(fmt.Sprintf("Failed to new producer: %v\n", err))
	}
	defer p.Close()

	topicPartition := &kafka.TopicPartition{
		Topic:     &topic,
		Partition: partition,
		Offset:    offset,
	}
	for i := 0; i < len(messages); i++ {
		err = p.Produce(&kafka.Message{
			TopicPartition: *topicPartition,
			Value:          []byte(messages[i]),
			Key:            []byte(keys[i]),
			Headers:        nil},
			nil)
		if err != nil {
			Fail(fmt.Sprintf("Failed to produce message to kafka %v\n", err))
		}

		e := <-p.Events()
		var m *kafka.Message
		switch event := e.(type) {
		case *kafka.Message:
			m = e.(*kafka.Message)
		case kafka.Error:
			Fail(fmt.Sprintf("%% Error: %v\n", event))
		default:
			Fail(fmt.Sprintf("%% Unhandled event %T ignored: %v\n", event, event))
		}
		if m.TopicPartition.Error != nil {
			Fail(fmt.Sprintf("Delivery failed: %v\n", m.TopicPartition.Error))
		}
	}

	p.Flush(2 * 1000)
}

func writeToTopic(messages []string, brokers string, topic string, partition int32, offset kafka.Offset) {
	keys := make([]string, len(messages))
	writeToTopicWithKey(messages, keys, brokers, topic, partition, offset)
}

func createTopic(topic string, cntPartitions int, brokers ...string) {
	_, err := exec.LookPath("kafka-topics")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'kafka-topics': %v", err))
	}
	var zookeeper string

	if len(brokers) > 0 {
		zookeeper = strings.Split(brokers[0], ":")[0]
	} else {
		zookeeper = "localhost"
	}

	command := exec.Command("kafka-topics", "--delete", "--zookeeper", fmt.Sprintf("%s:2181", zookeeper), "--topic", topic)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("Cannot delete topic '%s': %v\n", topic, string(output)))
	}

	time.Sleep(time.Second)
	command = exec.Command("kafka-topics", "--create", "--zookeeper", fmt.Sprintf("%s:2181", zookeeper),
		"--replication-factor", "1", "--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
	command.Wait()
	output, err = command.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("Cannot create topic '%s': %v", topic, string(output)))
	}
	time.Sleep(time.Second)
}

func kafkaWriteMessages(message []string, config *Config) {
	createTopic(config.Kafka.Input.Source.Topic, 1)
	writeToTopic(message, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
}

func getConfigPath(configFile string) string {
	return path.Join("../config", configFile)
}

func getCoveragePath(configFile string) string {
	covPath := "/tmp/gpkafka_coverage"
	return path.Join(covPath, configFile)
}

func convertToCsvString(columns []string) string {
	buffer := bytes.Buffer{}
	w := csv.NewWriter(&buffer)
	w.Write(columns)
	w.Flush()
	return buffer.String()
}
