package end2end

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/dbconn"
	"github.com/pkg/errors"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload"
)

var GpsscliPath = "../../cli/gpsscli"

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

func gpsscliArgs(config string, args []string) (string, string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	output, jobID, err := kafkaSubmit(config)
	if err != nil {
		return output, "", err
	}
	startCmd := []string{"start", jobID}
	startCmd = append(startCmd, args...)
	output, err = kafkaCommandArgs(startCmd)
	if err != nil {
		return output, jobID, err
	}
	for _, arg := range args {
		if strings.Contains(arg, "--quit-at-eof") {
			output, err = kafkaCommandArgs([]string{"wait", jobID})
		}
	}
	return output, jobID, err
}

func KafkaLoaderEndEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof"})
	return output, err
}

func kafkaloaderEndEOFVerbose(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--verbose"})
	return output, err
}

func kafkaLoaderForceEarliestEndEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--force-reset-earliest"})
	return output, err
}

func kafkaLoaderForceLatestEndEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--force-reset-latest"})
	return output, err
}

func kafkaLoaderNoReuseEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--no-reuse"})
	return output, err
}

func kafkaCommandArgs(args []string) (string, error) {
	command := exec.Command(GpsscliPath, args...)
	output, err := command.CombinedOutput()
	gplog.Debug(string(output))
	if isPanicOutput(output) {
		Fail("gpsscli panic")
	}
	if err != nil {
		gplog.Debug("gpsscli runs failed %v", err)
	}
	exitCode := getExitCode(output)
	if exitCode != 0 {
		err = fmt.Errorf("")
	}
	return string(output), err
}

func kafkaLoaderArgs(args []string) (string, string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	output, err := kafkaCommandArgs(args)
	jobID := getJobIDFromLog(string(output))
	return output, jobID, err
}

func kafkaGetStatus(jobID string) (string, error) {
	return kafkaCommandArgs([]string{"status", jobID})
}

func kafkaSubmit(config string) (string, string, error) {
	output, err := kafkaCommandArgs([]string{"submit", config})
	jobID := getJobIDFromLog(string(output))
	return output, jobID, err
}

func kafkaStart(jobID string) (string, error) {
	return kafkaCommandArgs([]string{"start", jobID})
}

func kafkaStartEOF(jobID string) (string, error) {
	return kafkaCommandArgs([]string{"start", "--quit-at-eof", jobID})
}

func kafkaStop(jobID string) (string, error) {
	return kafkaCommandArgs([]string{"stop", jobID})
}

func kafkaWait(jobID string) (string, error) {
	return kafkaCommandArgs([]string{"wait", jobID})
}

func kafkaRemove(jobID ...string) (string, error) {
	args := append([]string{"remove"}, jobID...)
	return kafkaCommandArgs(args)
}

func kafkaProgress(jobID string) (*exec.Cmd, io.Reader) {
	command := exec.Command(GpsscliPath, "progress", jobID)
	stdout, _ := command.StdoutPipe()
	command.Start()
	return command, stdout
}

func kafkaLoaderDebug(config string, port string) (string, string, error) {
	return gpsscliArgs(config, []string{"--debug-port", port})
}

func kafkaLoader(config string) (string, string, error) {
	output, jobID, err := kafkaSubmit(config)
	if err != nil {
		return output, "", err
	}
	output, err = kafkaCommandArgs([]string{"start", jobID})
	return output, jobID, err
}

func kafkaLoaderVerbose(config string) (string, string, error) {
	return gpsscliArgs(config, []string{"--verbose"})
}

func kafkaLoaderForceEarliest(config string) (string, string, error) {
	return gpsscliArgs(config, []string{"--force-reset-earliest"})
}

func kafkaLoaderForceLatest(config string) (string, string, error) {
	return gpsscliArgs(config, []string{"--force-reset-latest"})
}

func waitStatus(jobID string, status string, timeout int) bool {
	statusChanged := false
	for i := 0; i < timeout; i++ {
		output, err := kafkaGetStatus(jobID)
		if err != nil {
			gplog.Debug("kafka get status failed: %v", err)
			break
		}
		if strings.Contains(output, status) {
			statusChanged = true
			break
		}
		time.Sleep(1 * time.Second)
	}
	return statusChanged
}

func kafkaHistory(config string, mode string) (string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	command := exec.Command(GpsscliPath, "history",
		"--show-commit-history",
		mode,
		config)
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("gpsscli history failed:%s", err))
		Fail("gpsscli history failed")
	}
	return string(output), err
}

func kafkaVersion() (string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	command := exec.Command(GpsscliPath, "--version")
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("gpkafka version failed:%s", err))
		Fail("gpkafka version failed")
	}
	return string(output), err
}

func getStartOffsetFromLog(output string) []int {
	r, _ := regexp.Compile("Setup Worker:.: topic 'test.', partition ., offset ([0-9]*)")
	matches := r.FindAllString(output, -1)
	if matches == nil {
		Fail("can't get offset from log")
	}
	offsets := make([]int, len(matches))
	for _, m := range matches {
		var worker, topic, part, offset int
		fmt.Sscanf(m, "Setup Worker:%d: topic 'test%d', partition %d, offset %d",
			&worker, &topic, &part, &offset)
		offsets[part] = offset
	}
	return offsets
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

func WriteToTopic(messages []string, brokers string, topic string, partition int32, offset kafka.Offset) {
	keys := make([]string, len(messages))
	writeToTopicWithKey(messages, keys, brokers, topic, partition, offset)
}

func writeToTopicWithInterval(messages []string, brokers string, topic string, partition int32, offset kafka.Offset, interval time.Duration) {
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

		time.Sleep(interval)
	}

	p.Flush(2 * 1000)
}

func TruncateTopic(brokers string, topic string, partitions []int32) {
	_, err := exec.LookPath("kafka-delete-records")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'kafka-delete-records': %v", err))
	}

	parts := []string{}
	for _, p := range partitions {
		s := fmt.Sprintf(`{"topic": "%s", "partition": %v, "offset": -1}`, topic, p)
		parts = append(parts, s)
	}
	config := fmt.Sprintf(`{"partitions": [%s], "version":1}`, strings.Join(parts, ","))

	f := fmt.Sprintf("/tmp/%v.json", time.Now().UnixNano())
	file, err := os.Create(f)
	if err != nil {
		gplog.Fatal(nil, fmt.Sprintf("Cannot open file: %s\n", f))
	}
	defer file.Close()
	file.WriteString(config)

	command := exec.Command("kafka-delete-records", "--bootstrap-server", brokers, "--offset-json-file", f)
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Fatal(nil, fmt.Sprintf("Cannot truncate topic '%s': %v\n", topic, string(output)))
	}
}

func DropHistoryTables(conn *dbconn.DBConn) {
	type SchemaTable struct {
		Schemaname *string
		Tablename  *string
	}
	tables := make([]SchemaTable, 0)
	sql := fmt.Sprintf("SELECT schemaname, tablename FROM pg_tables WHERE tablename LIKE 'gpkafka_tbl_%%'")
	err := conn.Select(&tables, sql)
	if err != nil {
		gplog.Info("select table name error %v", err)
	}
	for i := 0; i < len(tables); i++ {
		_, err := conn.Exec(fmt.Sprintf("DROP TABLE IF EXISTS  %s.%s", *tables[i].Schemaname, *tables[i].Tablename))
		if err != nil {
			gplog.Info("drop table %s.%s error: %v", *tables[i].Schemaname, *tables[i].Tablename, err)
		}
	}
}

type KafkaTopicControl struct {
	zookeeper string
}

func NewKafkaTopicControl(zookeeper string) *KafkaTopicControl {
	_, err := exec.LookPath("kafka-topics")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'kafka-topics': %v", err))
	}

	control := &KafkaTopicControl{
		zookeeper: zookeeper,
	}
	return control
}

func (ctrl *KafkaTopicControl) Create(topic string, cntPartitions int) {
	command := exec.Command("kafka-topics", "--create", "--zookeeper", ctrl.zookeeper,
		"--replication-factor", "1", "--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("Cannot create topic '%s': %v", topic, string(output)))
	}
}

func (ctrl *KafkaTopicControl) Delete(topic string) {
	command := exec.Command("kafka-topics", "--delete", "--zookeeper", ctrl.zookeeper, "--topic", topic)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("Cannot delete topic '%s': %v\n", topic, string(output)))
	}
}

func (ctrl *KafkaTopicControl) Exist(topic string) bool {
	command := exec.Command("kafka-topics", "--list", "--zookeeper", ctrl.zookeeper, "--topic", topic)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("Cannot list topic '%s': %v\n", topic, string(output)))
	}
	return strings.Contains(string(output), topic)
}

func (ctrl *KafkaTopicControl) Alter(topic string, cntPartitions int) {
	command := exec.Command("kafka-topics", "--alter", "--zookeeper", ctrl.zookeeper,
		"--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("Cannot alter topic '%s': %v", topic, string(output)))
	}
}

func CreateTopic(topic string, cntPartitions int, brokers ...string) {
	var zookeeper string

	if len(brokers) > 0 {
		zookeeper = strings.Split(brokers[0], ":")[0]
	} else {
		zookeeper = "localhost"
	}
	zookeeper = zookeeper + ":2181"

	ctrl := NewKafkaTopicControl(zookeeper)
	if ctrl.Exist(topic) {
		gplog.Debug("topic %s exists, reuse it", topic)
		return
	}

	ctrl.Delete(topic)
	time.Sleep(time.Second)
	ctrl.Create(topic, cntPartitions)
	time.Sleep(time.Second)
}

func KafkaWriteMessages(message []string, config *Config) {
	source := &config.Kafka.Input.Source
	TruncateTopic(source.Brokers, source.Topic, []int32{0})
	WriteToTopic(message, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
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
func getJobIDFromLog(output string) string {
	logPrefix := "JobID: "
	reg, _ := regexp.Compile(fmt.Sprintf("%s([0-9a-fA-F]*)", logPrefix))
	index := reg.FindStringIndex(output)
	if index == nil {
		gplog.Info("Can't get JobID from log: %s", output)
		return ""
	}
	return output[index[0]+len(logPrefix) : index[1]]
}

func ParseHistoryRecord(line string) (*kafkaload.HistoryRecordV1, error) {
	//PartitionID, StartTime, EndTime, BeginOffset, EndOffset
	columns := strings.Split(line, "\t")
	record := &kafkaload.HistoryRecordV1{}
	var err error

	if len(columns) < 5 {
		gplog.Fatal(errors.Errorf("Invalid columns:%s", line), "")
	}
	gplog.Debug("partitionID is %v", columns[0])
	partitionID, err := strconv.Atoi(columns[0])
	record.PartitionID = int32(partitionID)
	gplog.FatalOnError(err, "PartitionID is invalid")
	record.StartTime, err = time.Parse(time.RFC3339, columns[1])
	gplog.FatalOnError(err, "StartTime is invalid")
	record.EndTime, err = time.Parse(time.RFC3339, columns[2])
	gplog.FatalOnError(err, "EndTime is invalid")
	record.BeginOffset, err = strconv.ParseInt(columns[3], 10, 64)
	gplog.FatalOnError(err, "BeginOffset is invalid")
	record.EndOffset, err = strconv.ParseInt(columns[4], 10, 64)
	gplog.FatalOnError(err, "EndOffset is invalid")

	return record, nil
}
