package utils

import (
	"fmt"
	"net"
	"os/exec"
	"path"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	"github.com/onsi/gomega/gexec"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var LoaderType string
var Loader KafkaLoader
var TestdbConn db.GPDBConnection

func SetUp() {
	var err error
	gplog.InitializeLogging("gpkafkaload_end2end", "./")
	exec.Command("pkill", "gpss.test").Run()
	exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	err = exec.Command("createdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}
	exec.Command("./add_user.bash", "testdb").Run()
	configFile := GetConfigPath("simple_correct.yml")
	config := ParseConfig(configFile)
	TestdbConn, err = db.OpenDBConn("testdb", config.User, config.Password, config.Host, config.Port)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}

	CreateTopic("test1", 1, config.Kafka.Input.Source.Brokers)
	CreateTopic("test2", 2, config.Kafka.Input.Source.Brokers)
	CreateTopic("test3", 3, config.Kafka.Input.Source.Brokers)
	testhelper.AssertQueryRuns(TestdbConn, `CREATE EXTENSION IF NOT EXISTS gpss;`)
	initLoader()
}

func SetUpWithGpss(covFile string) {
	SetUp()
	//start gpss server
	err := exec.Command(path.Join(ProjectPath, "gpss.test"), "-test.coverprofile", path.Join("/tmp/gpkafka_coverage", covFile),
		"-gpss-args", "--debug-port", "-gpss-args", "9999").Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	waitForGpssStarted()
}

func StartGpssWithConfig(configFile string) {
	//start gpss server
	exec.Command("pkill", "gpss.test").Run()
	err := exec.Command(path.Join(ProjectPath, "gpss.test"), "--gpss-args", configFile,
		"-gpss-args", "--debug-port", "-gpss-args", "9999").Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	waitForGpssStarted()
}

func waitForGpssStarted() {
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

//Init loader
func initLoader() {
	switch LoaderType {
	case "":
		Loader = &KafkaLoaderCombined{}
		fmt.Println("Using commands combined loader")
	case "cli":
		Loader = &GpsscliLoader{}
		fmt.Println("Using gpsscli loader")
	default:
		Fail("unsupported loader type:")
	}
}

func Clean() {
	if TestdbConn != nil {
		// TODO handle err, maybe not needed?
		var _ = TestdbConn.Close()
	}
	gexec.CleanupBuildArtifacts()
	exec.Command("pkill", "-SIGUSR1", "gpss.test").Run()
}
