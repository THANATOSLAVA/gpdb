package utils

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

func GetPartitionOffset(brokers string, topic string, partition int32) int64 {
	configMap := &kafka.ConfigMap{
		"bootstrap.servers": brokers,
		"group.id":          0,
	}
	c, err := kafka.NewConsumer(configMap)
	if err != nil {
		panic(err)
	}
	defer c.Close()

	_, high, err := c.QueryWatermarkOffsets(topic, partition, 1000)
	if err != nil {
		panic(err)
	}
	return high
}

func WriteToTopicWithKey(messages []string, keys []string, brokers string, topic string, partition int32, offset kafka.Offset) {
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
	}

	for range messages {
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
	WriteToTopicWithKey(messages, keys, brokers, topic, partition, offset)
}

func WriteToTopicWithInterval(messages []string, brokers string, topic string, partition int32, offset kafka.Offset, interval time.Duration) {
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
	output, err := command.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("Cannot create topic '%s': %v", topic, string(output)))
	}
}

func (ctrl *KafkaTopicControl) Delete(topic string) {
	command := exec.Command("kafka-topics", "--delete", "--zookeeper", ctrl.zookeeper, "--topic", topic)
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("Cannot delete topic '%s': %v\n", topic, string(output)))
	}
}

func (ctrl *KafkaTopicControl) Exist(topic string) bool {
	command := exec.Command("kafka-topics", "--list", "--zookeeper", ctrl.zookeeper, "--topic", topic)
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("Cannot list topic '%s': %v\n", topic, string(output)))
	}
	return strings.Contains(string(output), topic)
}

func (ctrl *KafkaTopicControl) Alter(topic string, cntPartitions int) {
	command := exec.Command("kafka-topics", "--alter", "--zookeeper", ctrl.zookeeper,
		"--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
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
		zookeeper = KafkaHost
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

func KafkaWriteMessages(message []string, config *ForeignSourceJobConfig) {
	source := &config.Source
	TruncateTopic(source.Brokers, source.Topic, []int32{0})
	WriteToTopic(message, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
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
	defer os.Remove(f)
	defer file.Close()
	_, err = file.WriteString(config)
	if err != nil {
		Fail(fmt.Sprintf("Cannot write config file, error: %v", err))
	}

	command := exec.Command("kafka-delete-records", "--bootstrap-server", brokers, "--offset-json-file", f)
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Fatal(nil, fmt.Sprintf("Cannot truncate topic '%s': %v\n", topic, string(output)))
	}
}
