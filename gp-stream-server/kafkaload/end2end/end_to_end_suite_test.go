package end2end

import (
	"fmt"
	"os/exec"
	"path"
	"strings"
	"testing"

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
	return string(output), err
}

func readFromKafka(config *kafkaload.Config, group int) string {
	kafkaR := kafkaload.KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          group,
		SessionTimeOut: 6000,
	}

	kafkaR.Connect()

	kafkaR.SetPartition(0)
	rowContent := kafkaR.ReadOnce(100)
	return rowContent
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
	var kafkaGroupID int
	BeforeSuite(func() {
		var err error
		testhelper.SetupTestLogger()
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
		kafkaGroupID = 10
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
		//TODO: write string to kafka instead
		kafkaOneContent := "hahaha"

		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			kafkaGroupID++
		})
		It("extract a string from kafka", func() {
			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)
			content := readFromKafka(config, kafkaGroupID)
			Expect(content).To(Equal(kafkaOneContent))
		})
		It("load a string from kafka into database", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct.yml")
			kafkaLoader(kafkaloaderPath, configFile)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", kafkaOneContent))
			Expect(result[0]).To(Equal(1))
		})
	})

	Describe("kafkareader end to end test", func() {
		//TODO: write string to kafka instead
		kafkaOneContent := "hahaha"

		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			kafkaGroupID++
		})

		It(`librdkafka should get "connection refused" if broker port is invalid`, func() {
			configFile := getConfigPath("end2end_test_kafka_connection_refused.yml")
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())
		})

		It("gpkafkaload should proceed if the broker-list contains invalid brokers", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_contains_invalid_brokers.yml")
			output, err := kafkaLoader(kafkaloaderPath, configFile)
			Expect(err).Should(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", kafkaOneContent))
			Expect(result[0]).To(Equal(1))
		})
	})
})
