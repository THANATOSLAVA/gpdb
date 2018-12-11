package ssltest

import (
	"fmt"
	"net"
	"os/exec"
	"testing"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func TestSSL(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var testdbConn db.GPDBConnection
var _ = BeforeSuite(func() {
	var err error
	gplog.InitializeLogging("gpkafkaload_end2end", "./")
	exec.Command("pkill", "gpss.test").Run()
	exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	err = exec.Command("createdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	configFile := getConfigPath("simple_correct.yml")
	config := ParseConfig(configFile)
	testdbConn, err = db.OpenDBConn("testdb", config.User, "", config.Host, config.Port)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}
	CreateTopic("test1", 1, config.Kafka.Input.Source.Brokers)
	CreateTopic("test2", 2, config.Kafka.Input.Source.Brokers)
	CreateTopic("test3", 3, config.Kafka.Input.Source.Brokers)
	testhelper.AssertQueryRuns(testdbConn.Connection(), `CREATE EXTENSION IF NOT EXISTS gpss;`)
})

func startGpss(configFile string) {
	err := exec.Command("../../../gpss.test", "-test.coverprofile", "/tmp/gpkafka_coverage/kafka_cov_gpss_ssl", "--gpss-args", configFile).Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	// wait until gpss is fully started
	for {
		conn, err := net.Dial("tcp", "127.0.0.1:5000")
		if err == nil {
			conn.Close()
			break
		}
		time.Sleep(time.Millisecond * 100)
	}

}

func stopGpss() {
	exec.Command("pkill", "-SIGUSR1", "gpss.test").Run()
}

var _ = AfterSuite(func() {
	if testdbConn != nil {
		testdbConn.Close()
	}
	gexec.CleanupBuildArtifacts()
})
