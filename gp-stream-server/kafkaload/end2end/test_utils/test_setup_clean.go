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
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var (
	LoaderType  string
	Loader      KafkaLoader
	TestdbConn  db.GPDBConnection
	GpssProgram string
	GpssHost    string
	GpdbHost    string
	KafkaHost   string
)

func init() {
	//default value
	GpssProgram = "gpss.test"
	GpssHost = "localhost"
	GpdbHost = "localhost"
	KafkaHost = "localhost"

}

func SetUp() {
	var err error
	gplog.InitializeLogging("gpkafkaload_end2end", "./")
	killGpss()
	exec.Command("dropdb", "-h", GpdbHost, "-U", "gpadmin", "testdb").Run()
	err = exec.Command("createdb", "-h", GpdbHost, "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}
	exec.Command("./add_user.bash", "testdb").Run()
	var configFile string
	if KafkaHost != "localhost" || GpdbHost != "localhost" {
		configFile = GetConfigPath("simple_correct_crossload.yml")
	} else {
		configFile = GetConfigPath("simple_correct.yml")
	}

	config := ParseConfigForTest(configFile)
	TestdbConn, err = db.OpenDBConn("testdb",
		config.DBConnection.User, config.DBConnection.Password,
		config.DBConnection.Host, config.DBConnection.Port)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}

	CreateTopic("test1", 1, config.Kafka.Input.Source.Brokers)
	CreateTopic("test2", 2, config.Kafka.Input.Source.Brokers)
	CreateTopic("test3", 3, config.Kafka.Input.Source.Brokers)
	initLoader()
	createGpssExtension(config)
}

func createGpssExtension(config *kafkaconfig.Config) {
	extdbConn, err := db.OpenDBConn("testdb", config.DBConnection.User, config.DBConnection.Password, config.DBConnection.Host, config.DBConnection.Port)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v for extension", err))
	}
	testhelper.AssertQueryRuns(extdbConn, `CREATE EXTENSION IF NOT EXISTS gpss;`)
	extdbConn.Close()
}

func SetUpWithGpss(covFile string) {
	SetUp()
	//start gpss server
	err := exec.Command(path.Join(ProjectPath, GpssProgram), "-test.coverprofile", path.Join("/tmp/gpkafka_coverage", covFile),
		"-gpss-args", "--debug-port", "-gpss-args", "9999").Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	WaitForGpssStarted()
}

func StartGpssWithConfig(configFile string) {
	//start gpss server
	exec.Command("pkill", GpssProgram).Run()
	err := exec.Command(path.Join(ProjectPath, GpssProgram), "--gpss-args", configFile,
		"-gpss-args", "--debug-port", "-gpss-args", "9999").Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	WaitForGpssStarted()
}

func WaitForGpssStarted() {
	// wait until gpss is fully started
	for {
		conn, err := net.Dial("tcp", fmt.Sprintf("%s:5000", GpssHost))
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

func killGpss() {
	if GpssHost == "localhost" {
		exec.Command("pkill", GpssProgram).Run()
	} else {
		// now remote gpss test directly use gpss, and gpss does not register SIGUSR1
		exec.Command("ssh", GpssHost, "pkill", GpssProgram).Run()
	}
}

func Clean() {
	if TestdbConn != nil {
		// TODO handle err, maybe not needed?
		var _ = TestdbConn.Close()
	}
	gexec.CleanupBuildArtifacts()
	killGpss()
}
