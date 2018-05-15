package end2end

import (
	"fmt"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"testing"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/kafkaload"
	"github.com/greenplum-db/gpss/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

func kafkaLoader(kafkaloaderPath string, args ...string) (string, error) {
	command := exec.Command(kafkaloaderPath, args...)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("gpkafkaload says:%s", string(output)))
	}
	return string(output), err
}

func readFromKafka(config *kafkaload.Config) string {
	kafkaR := kafkaload.KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          0,
		SessionTimeOut: 2000,
	}

	defer kafkaR.Close()
	kafkaR.Connect()

	kafkaR.SetPartition(0)
	rowContent := kafkaR.ReadOnce(2000)
	return rowContent
}

func writeToTopic(message string, brokers string, topicPartition *kafka.TopicPartition) {
	p, err := kafka.NewProducer(&kafka.ConfigMap{"bootstrap.servers": brokers})
	if err != nil {
		Fail(fmt.Sprintf("Failed to new producer: %v\n", err))
	}

	err = p.Produce(&kafka.Message{
		TopicPartition: *topicPartition,
		Value:          []byte(message),
		Headers:        nil},
		nil)
	if err != nil {
		Fail(fmt.Sprintf("Failed to produce message to kafka %v\n", err))
	}
	defer p.Close()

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
	} else {
		gplog.Debug("Delivered message to topic %s [%d] at offset %v\n",
			*m.TopicPartition.Topic, m.TopicPartition.Partition, m.TopicPartition.Offset)
	}
}

func createTopic(topic string, cntPartitions int) {
	_, err := exec.LookPath("kafka-topics.sh")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'kafka-topics.sh': %v", err))
	}

	command := exec.Command("kafka-topics.sh", "--delete", "--zookeeper", "localhost:2181", "--topic", topic)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		fmt.Printf("Cannot delete topic '%s': %v\n", topic, string(output))
	}

	command = exec.Command("kafka-topics.sh", "--create", "--zookeeper", "localhost:2181",
		"--replication-factor", "1", "--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
	command.Wait()
	output, err = command.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("Cannot create topic '%s': %v", topic, string(output)))
	}
}

func kafkaWriteMessage(message string, config *kafkaload.Config) {
	cntPartition := 1
	topicPartition := &kafka.TopicPartition{
		Topic:     &config.Kafka.Input.Source.Topic,
		Partition: int32(cntPartition - 1),
		Offset:    kafka.OffsetBeginning,
	}
	createTopic(config.Kafka.Input.Source.Topic, cntPartition)
	writeToTopic(message, config.Kafka.Input.Source.Brokers, topicPartition)
}

func getConfigPath(configFile string) string {
	return path.Join("../config", configFile)
}

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var _ = Describe("kafkloader end to end integration tests", func() {
	var testdbConn db.GPDBConnection
	var kafkaloaderPath string
	BeforeSuite(func() {
		var err error
		gplog.InitializeLogging("gpkafkaload_end2end", "./")
		exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		err = exec.Command("createdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		if err != nil {
			Fail(fmt.Sprintf("Could not create testdb: %v", err))
		}

		configFile := getConfigPath("simple_correct.yml")
		config := kafkaload.ParseConfig(configFile)
		testdbConn, err = db.OpenDBConn("testdb", config.User, config.Host, config.Port)
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
		}

		//TODO: install kafkaloder to gopath
		kafkaloaderPath = "../../gpkafkaload"
	})
	AfterSuite(func() {
		if testdbConn != nil {
			testdbConn.Close()
		}

		gexec.CleanupBuildArtifacts()
		err := exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		if err != nil {
			Fail(fmt.Sprintf("Could not drop testdb: %v\n", err))
		}
	})

	Describe("end to end kafkaloader tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("extract a string from kafka", func() {
			message := "test string"

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)

			content := readFromKafka(config)
			Expect(content).To(Equal(message))
		})

		It("load a string from kafka into database", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			message := "test string2"

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)

			kafkaLoader(kafkaloaderPath, configFile)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
	})

	Describe("kafkareader end to end test", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("gpkafkaload should proceed if the broker-list contains invalid brokers", func() {
			message := "test string"
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_contains_invalid_brokers.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)

			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).Should(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
	})
})
