package testutil

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
)

// WriteToTopicInTransaction writes kafka message within transaction.
// Control whether it's committed or aborted with "commit" parameter
func WriteToTopicInTransaction(messages []string, brokers string, topic string, partition int32, commit bool) {
	txnid := fmt.Sprintf("txn%v", time.Now().UnixNano())
	p, err := rdkafka.NewProducer(brokers, topic, txnid)
	if err != nil {
		panic(err)
	}

	err = p.BeginTransaction()
	if err != nil {
		panic(err)
	}
	for _, msg := range messages {
		err = p.Produce(nil, []byte(msg), partition)
		if err != nil {
			panic(err)
		}
	}
	p.Flush()
	if commit {
		err = p.CommitTransaction()
	} else {
		err = p.AbortTransaction()
	}
	if err != nil {
		panic(err)
	}

	err = p.Close()
	if err != nil {
		panic(err)
	}
}

func WriteToTopicInTransactionDeloyAbort(messages []string, brokers string, topic string, partition int32, delay time.Duration) {
	txnid := fmt.Sprintf("txn%v", time.Now().UnixNano())
	p, err := rdkafka.NewProducer(brokers, topic, txnid)
	if err != nil {
		panic(err)
	}

	err = p.BeginTransaction()
	if err != nil {
		panic(err)
	}
	for _, msg := range messages {
		err = p.Produce(nil, []byte(msg), partition)
		if err != nil {
			panic(err)
		}
	}
	p.Flush()
	time.Sleep(delay)
	err = p.AbortTransaction()
	if err != nil {
		panic(err)
	}
	p.Flush()

	err = p.Close()
	if err != nil {
		panic(err)
	}
	time.Sleep(delay)
}

// GetPartitionOffset returns latest offset of partition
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

func toBinary(m []string) [][]byte {
	b := make([][]byte, len(m))
	for i := 0; i < len(m); i++ {
		b[i] = []byte(m[i])
	}
	return b
}

// WriteToTopicWithKey writes kafka message with key and value.
func WriteToTopicWithKey(messages []string, keys []string, brokers string, topic string, partition int32, offset kafka.Offset, truncate bool) {
	WriteToTopicBinaryWithKey(toBinary(messages), toBinary(keys), brokers, topic, partition, offset, truncate)
}

func WriteToTopicBinaryWithKey(messages [][]byte, keys [][]byte, brokers string, topic string, partition int32, offset kafka.Offset, truncate bool) {
	p, err := kafka.NewProducer(&kafka.ConfigMap{"bootstrap.servers": brokers})
	if err != nil {
		panic(fmt.Sprintf("Failed to new producer: %v\n", err))
	}
	defer p.Close()

	if truncate {
		metadata, err := p.GetMetadata(&topic, false, 1000)
		if err != nil {
			panic(fmt.Sprintf("Failed to get metadata: %v\n", err))
		}
		tp := metadata.Topics[topic]
		partitions := make([]int32, len(tp.Partitions))
		for i, p := range tp.Partitions {
			partitions[i] = p.ID
		}
		TruncateTopic(brokers, topic, partitions)
	}

	topicPartition := &kafka.TopicPartition{
		Topic:     &topic,
		Partition: partition,
		Offset:    offset,
	}

	for i := 0; i < len(messages); i++ {
		err = p.Produce(&kafka.Message{
			TopicPartition: *topicPartition,
			Value:          messages[i],
			Key:            keys[i],
			Headers:        nil},
			nil)
		if err != nil {
			panic(fmt.Sprintf("Failed to produce message to kafka %v\n", err))
		}
	}

	for i := 0; i < len(messages); i++ {
		e := <-p.Events()
		var m *kafka.Message
		switch event := e.(type) {
		case *kafka.Message:
			m = e.(*kafka.Message)
		case kafka.Error:
			panic(fmt.Sprintf("%% Error: %v\n", event))
		default:
			panic(fmt.Sprintf("%% Unhandled event %T ignored: %v\n", event, event))
		}
		if m.TopicPartition.Error != nil {
			panic(fmt.Sprintf("Delivery failed: %v\n", m.TopicPartition.Error))
		}
	}

	p.Flush(2 * 1000)
}

// WriteToTopic writes kafka messages with empty key
func WriteToTopic(messages []string, brokers string, topic string, partition int32, offset kafka.Offset, truncate bool) {
	keys := make([]string, len(messages))
	WriteToTopicWithKey(messages, keys, brokers, topic, partition, offset, truncate)
}

// WriteToTopicWithInterval writes kafka messages one by one and sleep for one second each.
func WriteToTopicWithInterval(messages []string, brokers string, topic string, partition int32, offset kafka.Offset, interval time.Duration) {
	p, err := kafka.NewProducer(&kafka.ConfigMap{"bootstrap.servers": brokers})
	if err != nil {
		panic(fmt.Sprintf("Failed to new producer: %v\n", err))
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
			panic(fmt.Sprintf("Failed to produce message to kafka %v\n", err))
		}

		e := <-p.Events()
		var m *kafka.Message
		switch event := e.(type) {
		case *kafka.Message:
			m = e.(*kafka.Message)
		case kafka.Error:
			panic(fmt.Sprintf("%% Error: %v\n", event))
		default:
			panic(fmt.Sprintf("%% Unhandled event %T ignored: %v\n", event, event))
		}
		if m.TopicPartition.Error != nil {
			panic(fmt.Sprintf("Delivery failed: %v\n", m.TopicPartition.Error))
		}

		time.Sleep(interval)
	}

	p.Flush(2 * 1000)
}

// KafkaTopicControl contains kafka topic operations
type KafkaTopicControl struct {
	zookeeper string
}

// NewKafkaTopicControl creates KafkaTopicControl
func NewKafkaTopicControl(zookeeper string) *KafkaTopicControl {
	_, err := exec.LookPath("kafka-topics")
	if err != nil {
		panic(fmt.Sprintf("Cannot find 'kafka-topics': %v", err))
	}

	control := &KafkaTopicControl{
		zookeeper: zookeeper,
	}
	return control
}

// Create creates a new topic
func (ctrl *KafkaTopicControl) Create(topic string, cntPartitions int) {
	command := exec.Command("kafka-topics", "--create", "--zookeeper", ctrl.zookeeper,
		"--replication-factor", "1", "--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
	output, err := command.CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("Cannot create topic '%s': %v", topic, string(output)))
	}
}

// Delete deletes a topic
func (ctrl *KafkaTopicControl) Delete(topic string) {
	command := exec.Command("kafka-topics", "--delete", "--zookeeper", ctrl.zookeeper, "--topic", topic)
	output, err := command.CombinedOutput()
	if err != nil {
		fmt.Printf("Cannot delete topic '%s': %v\n", topic, string(output))
	}
}

func (ctrl *KafkaTopicControl) Exist(topic string) bool {
	command := exec.Command("kafka-topics", "--list", "--zookeeper", ctrl.zookeeper, "--topic", topic)
	output, err := command.CombinedOutput()
	if err != nil {
		fmt.Printf("Cannot list topic '%s': %v\n", topic, string(output))
	}
	return strings.Contains(string(output), topic)
}

// Alter add partition to topic
func (ctrl *KafkaTopicControl) Alter(topic string, cntPartitions int) {
	command := exec.Command("kafka-topics", "--alter", "--zookeeper", ctrl.zookeeper,
		"--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
	output, err := command.CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("Cannot alter topic '%s': %v", topic, string(output)))
	}
}

// CreateTopic creates a topic and delete old one if exists.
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
		return
	}
	ctrl.Create(topic, cntPartitions)
	time.Sleep(time.Second)
}

// KafkaWriteMessages truncates topic and write message to the topic using default partitioner.
func KafkaWriteMessages(message []string, config *kafkaconfig.ForeignSourceJobConfig) {
	source := &config.Source
	WriteToTopic(message, source.Brokers, source.Topic, -1, kafka.OffsetBeginning, true)
}

// TruncateTopic deletes exist message in the topic.
func TruncateTopic(brokers string, topic string, partitions []int32) {
	_, err := exec.LookPath("kafka-delete-records")
	if err != nil {
		panic(fmt.Sprintf("Cannot find 'kafka-delete-records': %v", err))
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
		panic(fmt.Sprintf("Cannot open file: %s\n", f))
	}
	defer os.Remove(f)
	defer file.Close()
	_, _ = file.WriteString(config)

	command := exec.Command("kafka-delete-records", "--bootstrap-server", brokers, "--offset-json-file", f)
	output, err := command.CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("Cannot truncate topic '%s': %v\n", topic, string(output)))
	}
}

// GetCommitted returns committed offset of partition
func GetCommitted(brokers, group, topic string, partitions []int32) []kafka.TopicPartition {
	topicPartitions := make([]kafka.TopicPartition, 0)
	// return empty if not highlevel consumer
	if ConsumerType != string(HighLevelConsumer) {
		return topicPartitions
	}

	configMap := &kafka.ConfigMap{
		"bootstrap.servers": brokers,
		"group.id":          group,
	}
	c, err := kafka.NewConsumer(configMap)
	if err != nil {
		panic(err)
	}
	defer c.Close()

	for _, part := range partitions {
		topicPartition := kafka.TopicPartition{
			Topic:     &topic,
			Partition: part,
		}
		topicPartitions = append(topicPartitions, topicPartition)
	}

	offsets, err := c.Committed(topicPartitions, 2000)
	if err != nil {
		panic(err)
	}
	return offsets
}
