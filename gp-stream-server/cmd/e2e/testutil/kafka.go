package testutil

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const GpssHost = "127.0.0.1"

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
	writeDataToTopic(p, topicPartition, messages, keys, nil)
}

// WriteToTopicWithHeader writes kafka message with header and value.
func WriteToTopicWithHeader(messages []string, headers [][]kafka.Header, brokers string, topic string, partition int32, offset kafka.Offset, truncate bool) {
	WriteToTopicBinaryWithHeader(toBinary(messages), headers, brokers, topic, partition, offset, truncate)
}

func WriteToTopicBinaryWithHeader(messages [][]byte, headers [][]kafka.Header, brokers string, topic string, partition int32, offset kafka.Offset, truncate bool) {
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
	writeDataToTopic(p, topicPartition, messages, nil, headers)
}

func writeDataToTopic(p *kafka.Producer, tp *kafka.TopicPartition, values [][]byte, keys [][]byte, headers [][]kafka.Header) {
	var (
		needKey    = len(values) == len(keys)
		needHeader = len(values) == len(headers)
	)
	for i := 0; i < len(values); i++ {
		message := &kafka.Message{
			TopicPartition: *tp,
			Value:          values[i],
		}
		if needKey {
			message.Key = keys[i]
		}
		if needHeader {
			message.Headers = headers[i]
		}
		if err := p.Produce(message, nil); err != nil {
			panic(fmt.Sprintf("Failed to produce message to kafka %v\n", err))
		}
	}

	for i := 0; i < len(values); i++ {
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

func WriteToTopicWithSaslOptions(messages []string, brokers string, topic string, partition int32) {
	p, err := kafka.NewProducer(&kafka.ConfigMap{
		"bootstrap.servers": brokers,
		"security.protocol": "SASL_PLAINTEXT",
		"sasl.mechanism":    "PLAIN",
		"sasl.username":     "df",
		"sasl.password":     "123456",
	})
	if err != nil {
		panic(fmt.Sprintf("Failed to new producer: %v\n", err))
	}
	defer p.Close()

	topicPartition := &kafka.TopicPartition{
		Topic:     &topic,
		Partition: partition,
	}
	keys := make([]string, len(messages))
	writeDataToTopic(p, topicPartition, toBinary(messages), toBinary(keys), nil)
}

// WriteToTopic writes kafka messages with empty key
func WriteToTopic(messages []string, brokers string, topic string, partition int32, offset kafka.Offset, truncate bool) {
	keys := make([]string, len(messages))
	WriteToTopicWithKey(messages, keys, brokers, topic, partition, offset, truncate)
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
	if ConsumerType != HighLevelConsumer {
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

func WaitForKafkaPartitionEOF(jobid string, partid int, offset int64) error {
	serverAddr := fmt.Sprintf("%s:5000", GpssHost)
	return WaitForKafkaPartitionEOFByServer(jobid, partid, offset, serverAddr)
}

func WaitForKafkaPartitionEOFByServer(jobid string, partid int, offset int64, serverAddr string) error {
	conn, err := grpc.Dial(serverAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	cli := api.NewJobServiceClient(conn)
	for {
		resp, err := cli.GetJobPartitionStatus(context.Background(), &api.GetJobPartitionStatusRequest{
			JobId:       jobid,
			PartitionId: int32(partid),
		})
		if err != nil {
			return err
		}

		// TODO lack of checking status is nil or not
		if resp.Eof && resp.Offset == offset {
			return nil
		}
		time.Sleep(time.Millisecond * 100)
	}
}
