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
	output, err := command.CombinedOutput()
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	gplog.Debug(string(output))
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
	defer p.Close()
	err = p.Produce(&kafka.Message{
		TopicPartition: *topicPartition,
		Value:          []byte(message),
		Headers:        nil},
		nil)
	if err != nil {
		Fail(fmt.Sprintf("Failed to produce message to kafka %v\n", err))
	}
	p.Flush(2 * 1000)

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
		gplog.Debug(fmt.Sprintf("Cannot delete topic '%s': %v\n", topic, string(output)))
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

	Describe("kafka loader end_to_end runs successfully", func() {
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
			message := "test string1"

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)

			kafkaLoader(kafkaloaderPath, configFile)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
	})

	Describe("kafka loader end_to_end exports kafka connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("gpkafkaload should run successfully if there is an invalid broker and a correct broker", func() {
			message := "test string2"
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
		It(`librdkafka should get "connection refused" if the only broker is invalid`, func() {
			configFile := getConfigPath("end2end_test_kafka_connection_refused.yml")
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())
		})
	})
	Describe("kafka loader end_to_end exports gpdb connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("failed to connect to gpdb, invalid port", func() {
			message := "test string3"
			configFile := getConfigPath("end2end_test_gpdb_connection_refused.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())
			Expect(strings.Contains(output, `Is the server running on host "localhost" and accepting`)).To(BeTrue())
			Expect(strings.Contains(output, `TCP/IP connections on port 5555?: Failed to connect to DB testdb`)).To(BeTrue())
		})

		It("non exist db", func() {
			message := "test string4"
			configFile := getConfigPath("end2end_test_invalid_db.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `Database "invalid_db" does not exist, exiting: Failed to connect to DB invalid_db`)).To(BeTrue())
		})

		It("non exist schema", func() {
			message := "test string5"
			configFile := getConfigPath("end2end_test_invalid_schema.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `schema "non_exist_schema" does not exist: Failed to insert into table tbl_1_column_text`)).To(BeTrue())
		})
		It("non exist table", func() {
			message := "test string6"
			configFile := getConfigPath("end2end_test_invalid_table.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `relation "public.non_exist_table" does not exist: Failed to insert into table non_exist_table`)).To(BeTrue())
		})
		It("non exist user name", func() {
			message := "test string7"
			configFile := getConfigPath("end2end_test_invalid_username.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessage(message, config)
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `no pg_hba.conf entry for host "127.0.0.1", user "invalid"`)).To(BeTrue())
		})
	})
})
