package gpkafka_end2end

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"testing"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"google.golang.org/grpc"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var testdbConn db.GPDBConnection
var gpkafkaPath = "../gpkafka"

var _ = BeforeSuite(func() {
	var err error
	gplog.InitializeLogging("gpkafka_end2end", "./")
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
	testhelper.AssertQueryRuns(testdbConn, `CREATE EXTENSION IF NOT EXISTS gpss;`)
})
var _ = AfterSuite(func() {
	if testdbConn != nil {
		// TODO handle err, maybe not needed?
		var _ = testdbConn.Close()
	}
	gexec.CleanupBuildArtifacts()
})

func getConfigPath(configFile string) string {
	return path.Join("../../kafkaload/config", configFile)
}

func gpkafkaLoaderArgsEOF(args []string) (string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	command := exec.Command(gpkafkaPath, args...)
	var err error
	output, err := command.CombinedOutput()
	gplog.Debug(string(output))
	if err != nil {
		gplog.Debug("gpkafkaload starts failed %v", err)
	}

	return string(output), err
}

func gpkafkaCheck(config string, mode string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"check", "--show-commit-history", mode, config})
}

func gpkafkaLoaderEndEOF(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", config})
}

func gpkafkaloaderEndEOFVerbose(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", "-v", config})
}

func gpkafkaLoaderForceEarliestEndEOF(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", "--force-reset-earliest", config})
}

func gpkafkaLoaderForceLatestEndEOF(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", "--force-reset-latest", config})
}

func gpkafkaCommandArgs(args []string) (*os.Process, *os.ProcessState, *bytes.Buffer) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	command := exec.Command(gpkafkaPath, args...)
	buf := &bytes.Buffer{}
	command.Stdout = buf
	err := command.Start()
	if err != nil {
		gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
		Fail("gpkafkaload failed")
	}

	// wait for gpkafka to create pid file
	pidFile := fmt.Sprintf("/tmp/gpkafka.%d", command.Process.Pid)
	for {
		_, err = os.Stat(pidFile)
		if err == nil {
			break
		} else {
			if os.IsNotExist(err) {
				time.Sleep(time.Second)
			} else {
				gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
				Fail("gpkafkaload failed")
			}
		}
	}

	return command.Process, command.ProcessState, buf
}

func gpkafkaLoader(config string) (*os.Process, *os.ProcessState, *bytes.Buffer) {
	return gpkafkaCommandArgs([]string{"load", config})
}

func gpkafkaLoaderForceEarliest(config string) (*os.Process, *os.ProcessState, *bytes.Buffer) {
	return gpkafkaCommandArgs([]string{"load", "--force-reset-earliest", config})
}

func gpkafkaLoaderForceLatest(config string) (*os.Process, *os.ProcessState, *bytes.Buffer) {
	return gpkafkaCommandArgs([]string{"load", "--force-reset-latest", config})
}

func WaitForGpkafkaJobStarted() error {
	conn, err := grpc.Dial("127.0.0.1:5000", grpc.WithInsecure())
	if err != nil {
		panic(err)
	}
	cli := api.NewGpkafkaClient(conn)
	for {
		list, err := cli.ListJobs(context.Background(), &api.ListJobRequest{
			ListAll: true,
		})
		if err != nil {
			return err
		}
		if len(list.JobList) > 0 {
			status, err := cli.GetJobStatus(context.Background(), &api.JobID{
				ID: list.JobList[0].ID,
			})
			if err != nil {
				return err
			}
			if status.Code != api.JobStatusCode_Stopped {
				return nil
			}
		}

		time.Sleep(time.Millisecond * 100)
	}
}
