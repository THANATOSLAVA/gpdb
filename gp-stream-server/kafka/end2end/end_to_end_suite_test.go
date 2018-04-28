package end2end

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/dbconn"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/greenplum-db/gpss/kafka/config"
	. "github.com/greenplum-db/gpss/kafka/loader"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

func kafkaloader(kafkaloaderPath string, args ...string) {
	command := exec.Command(kafkaloaderPath, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		fmt.Printf("%s", output)
		Fail(fmt.Sprintf("%v", err))
	}
	fmt.Println(string(output))
	return
}

func readFromKafka(config *Config, group int) string {
	kafkaR := KafkaReader{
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

func buildAndInstallBinaries() string {
	os.Chdir("..")
	command := exec.Command("go", "build", "-o", "kafkaloader")
	output, err := command.CombinedOutput()
	if err != nil {
		fmt.Printf("%s", output)
		Fail(fmt.Sprintf("%v", err))
	}
	os.Chdir("end2end")
	return fmt.Sprintf("../kafkaloader")
}
func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var _ = Describe("kafkloader end to end integration tests", func() {
	var testdbConn *dbconn.DBConn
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
		testdbConn = dbconn.NewDBConn("testdb", config.User, config.Host, config.Port)
		testdbConn.MustConnect(1)
		kafkaloaderPath = buildAndInstallBinaries()
		kafkaGroupID = 10
	})
	AfterSuite(func() {
		if testdbConn != nil {
			testdbConn.Close()
		}

		gexec.CleanupBuildArtifacts()
		err := exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		if err != nil {
			fmt.Printf("Could not drop testdb: %v\n", err)
		}
	})

	Describe("end to end kafkaloader tests", func() {
		kafkaOneContent := "hahaha"
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			kafkaGroupID++
		})
		It("insert one row into database", func() {
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			InsertOneRowIntoTable("test insert one row", config)
			result := make([]int, 0)
			testdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(1))
		})
		It("extract a string from kafka", func() {
			content := readFromKafka(config, kafkaGroupID)
			Expect(content).To(Equal(kafkaOneContent))
		})
		It("load a string from kafka into database", func() {
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			kafkaloader(kafkaloaderPath, configFile)
			result := make([]int, 0)
			testdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", kafkaOneContent))
			Expect(result[0]).To(Equal(1))
		})
	})
})
