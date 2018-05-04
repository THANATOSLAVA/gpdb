package end2end

import (
	"fmt"
	"os/exec"
	"testing"

	"github.com/greenplum-db/gpss/utils/db"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/greenplum-db/gpss/kafka/config"
	. "github.com/greenplum-db/gpss/kafka/loader"
	. "github.com/greenplum-db/gpss/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

func kafkaLoader(kafkaloaderPath string, args ...string) {
	command := exec.Command(kafkaloaderPath, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		fmt.Printf("%s", output)
		Fail(fmt.Sprintf("%v", err))
	}
	fmt.Println(string(output))
}

func readFromKafka(config *Config, group int) string {
	kafkaR := KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          group,
		SessionTimeOut: 6000,
	}

	err := kafkaR.Connect()
	if err != nil {
		fmt.Println("Failed to connect to kafka broker")
		return ""
	}

	err = kafkaR.SetPartition(0)
	if err != nil {
		fmt.Println("Failed to set partition")
		return ""
	}
	rowContent := kafkaR.ReadOnce(100)
	return rowContent
}
func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var _ = Describe("kafkloader end to end integration tests", func() {
	var testdbConn GPDBConnection
	var kafkaloaderPath string
	var kafkaGroupID int
	configFile := "config.yml"
	config, _ := ParseConfig(configFile)
	BeforeSuite(func() {
		var err error
		testhelper.SetupTestLogger()
		exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		err = exec.Command("createdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		if err != nil {
			Fail(fmt.Sprintf("Could not create testdb: %v", err))
		}
		testdbConn, err = db.OpenDBConn("testdb", config.User, config.Host, config.Port)
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
		}

		//TODO: install kafkaloder to gopath
		kafkaloaderPath = "../kafkaloader"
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
		kafkaOneContent := "hahaha"

		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			kafkaGroupID++
		})
		It("extract a string from kafka", func() {
			content := readFromKafka(config, kafkaGroupID)
			Expect(content).To(Equal(kafkaOneContent))
		})
		It("load a string from kafka into database", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			kafkaLoader(kafkaloaderPath, configFile)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", kafkaOneContent))
			Expect(result[0]).To(Equal(1))
		})
	})
})
