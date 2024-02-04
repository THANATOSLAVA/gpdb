package utils

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/IBM/sarama"

	"github.com/confluentinc/confluent-kafka-go/kafka"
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

func WriteBinaryToTopicWithKey(messages [][]byte, keys []string, brokers string, topic string, partition int32, offset kafka.Offset) {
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
			Value:          messages[i],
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

func WriteBinaryToTopic(messages [][]byte, brokers string, topic string, partition int32, offset kafka.Offset) {
	keys := make([]string, len(messages))
	WriteBinaryToTopicWithKey(messages, keys, brokers, topic, partition, offset)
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

// CreateTopic creates a topic if it does not exist.
func CreateTopic(topic string, cntPartitions int, brokers ...string) {
	start := time.Now()
	defer func() {
		end := time.Now()
		if cost := end.Sub(start).Milliseconds(); cost > 200 {
			fmt.Printf("[slow event] create topic costs: %dms\n", cost)
		}
	}()
	saramaConfig := sarama.NewConfig()
	saramaConfig.Version = sarama.V2_0_1_0
	saramaConfig.Admin.Timeout = 20 * time.Second
	admin, err := sarama.NewClusterAdmin(brokers, saramaConfig)
	if err != nil {
		panic(err)
	}
	defer admin.Close()

	meta, err := admin.DescribeTopics([]string{topic})
	if err != nil {
		panic(err)
	}
	// topic already exists
	if meta[0].Err != sarama.ErrUnknownTopicOrPartition {
		return
	}
	detail := &sarama.TopicDetail{NumPartitions: int32(cntPartitions), ReplicationFactor: 1}
	if err = admin.CreateTopic(topic, detail, false); err != nil && err != sarama.ErrTopicAlreadyExists {
		panic(err)
	}
}

func KafkaWriteMessages(message []string, config *ForeignSourceJobConfig) {
	source := &config.Source
	TruncateTopic(source.Brokers, source.Topic, []int32{0})
	WriteToTopic(message, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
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
