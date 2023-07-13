package utils

import (
	"context"
	"fmt"
	"net"
	"os"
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
	covPath     string
)

func init() {
	//default value
	GpssProgram = "gpss.test"
	GpssHost = "localhost"
	GpdbHost = "localhost"
	KafkaHost = "localhost"
	covPath = "/tmp/gpkafka_coverage"
	_ = os.MkdirAll(covPath, os.ModePerm)
}

// SetupLogAndUserAndDBAndKillGpss is a temporary function to handle setup process.
func SetupLogAndUserAndDBAndKillGpss() {
	gplog.InitializeLogging("gpkafkaload_end2end", "./")
	killGpss()
	_ = exec.Command("dropdb", "-h", GpdbHost, "-U", "gpadmin", "testdb").Run()
	err := exec.Command("createdb", "-h", GpdbHost, "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}
	err = exec.Command(path.Join(ProjectPath, "cmd/e2e/testdata/add_user.bash"), "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not add user for testdb: %v", err))
	}
}

// SetupDBconn setup db connection.
func SetupDBconn(config *kafkaconfig.ForeignSourceJobConfig) {
	var err error
	dsn := db.NewDataSourceName("testdb",
		config.DBConnection.User, config.DBConnection.Password,
		config.DBConnection.Host, config.DBConnection.Port)
	TestdbConn, err = db.OpenDBConn(context.Background(), dsn)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}
}

// SetupCreateKafkaTopic creates kafka topic.
func SetupCreateKafkaTopic(config *kafkaconfig.ForeignSourceJobConfig) {
	brokers := config.Source.Brokers
	topicsAndPartitions := map[string]int{
		"test1": 1,
		"test2": 2,
		"test3": 3,
	}
	for t, p := range topicsAndPartitions {
		CreateTopic(t, p, brokers)
	}
}

// Setup setup the evn for end2end tests. It's an intermediate function and should be replaced with cmd/e2e/testutil.
func SetUp() {
	SetupLogAndUserAndDBAndKillGpss()
	var configFile string
	if KafkaHost != "localhost" || GpdbHost != "localhost" {
		configFile = GetConfigPath("simple_correct_crossload.yml")
	} else {
		configFile = GetConfigPath("simple_correct.yml")
	}
	config := ParseConfigForTest(configFile)
	SetupDBconn(config)
	SetupCreateKafkaTopic(config)
	CreateGpssExtension(config)
	initLoader()
}

// CreateGpssExtension creates gpss extension.
func CreateGpssExtension(config *kafkaconfig.ForeignSourceJobConfig) {
	dsn := db.NewDataSourceName("testdb", config.DBConnection.User, config.DBConnection.Password, config.DBConnection.Host, config.DBConnection.Port)
	extdbConn, err := db.OpenDBConn(context.Background(), dsn)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v for extension", err))
	}
	testhelper.AssertQueryRuns(extdbConn, `CREATE EXTENSION IF NOT EXISTS gpss;`)
	testhelper.AssertQueryRuns(extdbConn, `CREATE EXTENSION IF NOT EXISTS dataflow;`)
	extdbConn.Close()
}

func SetUpWithGpss(covFile string) {
	SetUp()
	//start gpss server
	err := exec.Command(path.Join(ProjectPath, GpssProgram), "-test.coverprofile", path.Join(covPath, covFile),
		"-gpss-args", "--debug-port", "-gpss-args", "9999").Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	WaitForGpssStarted()
}

func StartGpssWithoutDebugPortCliOption(covFile string, gpssConfig string) {
	SetUp()
	//start gpss server
	err := exec.Command(path.Join(ProjectPath, GpssProgram), "-test.coverprofile", path.Join(covPath, covFile),
		"-gpss-args", gpssConfig).Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	WaitForGpssStarted()
}

func StartGpssWithConfig(configFile string) {
	//start gpss server
	_ = exec.Command("pkill", GpssProgram).Run()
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

// Init loader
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
		// ignore kill error because gpss may not exist
		_ = exec.Command("pkill", "-SIGUSR1", GpssProgram).Run()
	} else {
		// now remote gpss test directly use gpss, and gpss does not register SIGUSR1
		_ = exec.Command("ssh", GpssHost, "pkill", GpssProgram).Run()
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
