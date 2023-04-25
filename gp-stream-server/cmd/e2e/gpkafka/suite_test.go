package gpkafka_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/cmd"
	tutil "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _, suiteCanl = context.WithTimeout(context.Background(), 30*time.Minute)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var testdbConn db.GPDBConnection
var gpkafkaPath = "../../../gpkafka"
var configPath = "../testdata"
var partitions = []int32{0, 1}

func init() {
	// logger for kafkaload unit test
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
}

var _ = BeforeSuite(func() {
	var err error
	_ = exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	err = exec.Command("createdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	configFile := getConfigPath("simple_correct.yml")
	config := tutil.ParseConfigForTest(configFile)
	dsn := db.NewDataSourceName("testdb", config.DBConnection.User, "", config.DBConnection.Host, config.DBConnection.Port)
	testdbConn, err = db.OpenDBConn(context.Background(), dsn)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}
	tutil.CreateTopic("test1", 1, config.Source.Brokers)
	tutil.CreateTopic("test2", 2, config.Source.Brokers)
	tutil.CreateTopic("test3", 3, config.Source.Brokers)
	testhelper.AssertQueryRuns(testdbConn, `CREATE EXTENSION IF NOT EXISTS gpss;`)
})

var _ = AfterSuite(func() {
	if testdbConn != nil {
		// TODO handle err, maybe not needed?
		var _ = testdbConn.Close()
	}
	//gexec.CleanupBuildArtifacts()
	// there is no need to call this function since we don't call gexec to make temporary files
	suiteCanl()
})

func getConfigPath(configFile string) string {
	return path.Join(configPath, configFile)
}

func printTestMessage() {
	gpss.Glogger.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
}

// waitGpkafkaStartCommandArgs start the gpkafka command and wait util it starts a job

func gpkafkaLoaderArgsEOF(args []string) (string, error) {
	printTestMessage()
	command := exec.Command(gpkafkaPath, args...)
	var err error
	output, err := command.CombinedOutput()
	gpss.Glogger.Debug(string(output))
	if err != nil {
		gpss.Glogger.Debugf("gpkafkaload starts failed %v", err)
	}

	return string(output), err
}

// nolint
func gpkafkaHistory(config string, mode string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"history", "--show-commit-history", mode, config})
}

func gpkafkaLoaderEndEOF(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", config})
}

func gpkafkaLoaderEndEOFWithGpssConfig(config string, gpssConfig string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", config, "--config", gpssConfig})
}

// nolint
func gpkafkaloaderEndEOFVerbose(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", "-v", config})
}

// nolint
func gpkafkaLoaderForceEarliestEndEOF(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", "--force-reset-earliest", config})
}

// nolint
func gpkafkaLoaderForceLatestEndEOF(config string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", "--force-reset-latest", config})
}

func gpkafkaLoaderLogDirEndEOF(config string, logDir string) (string, error) {
	return gpkafkaLoaderArgsEOF([]string{"load", config, "--quit-at-eof", "--log-dir", logDir})
}

func gpkafkaLoader(ctx context.Context, config string) (*exec.Cmd, io.Reader) {
	return waitGpkafkaLoadStartCommandArgs(ctx, config)
}

func gpkafkaLoaderWithGpssConfig(ctx context.Context, config string, gpssConfig string) (*exec.Cmd, io.Reader) {
	return waitGpkafkaLoadStartCommandArgs(ctx, config, "--config", gpssConfig)
}

// nolint
func gpkafkaLoaderForceEarliest(ctx context.Context, config string) (*exec.Cmd, io.Reader) {
	return waitGpkafkaLoadStartCommandArgs(ctx, "--force-reset-earliest", config)
}

// nolint
func gpkafkaLoaderForceLatest(ctx context.Context, config string) (*exec.Cmd, io.Reader) {
	return waitGpkafkaLoadStartCommandArgs(ctx, "--force-reset-latest", config)
}

func fatalOnError(err error) {
	if nil != err {
		gpss.Glogger.Fatal(err)
	}
}

type syncedBuffer struct {
	b    bytes.Buffer
	lock sync.Mutex
}

func (b *syncedBuffer) Read(p []byte) (n int, err error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.b.Read(p)
}
func (b *syncedBuffer) Write(p []byte) (n int, err error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.b.Write(p)
}

// it return the load cmd and output
func waitGpkafkaLoadStartCommandArgs(ctx context.Context, args ...string) (cmdLoad *exec.Cmd, output io.Reader) {
	printTestMessage()
	args = append([]string{"load"}, args...)
	cmdLoad = exec.CommandContext(ctx, gpkafkaPath, args...)
	startChan := make(chan struct{})
	// stdout needs to be written in the goroutine by scanner, at the same time, it might be read from the returned
	// output which is a wrapper of it by MutliReader.
	// This tries to solve the flaky test "exits after receiving Ctrl+C and print message".
	var stdOut = new(syncedBuffer)
	stdPipe, err := cmdLoad.StdoutPipe()
	fatalOnError(err)
	stdErr, err := cmdLoad.StderrPipe()
	fatalOnError(err)
	output = io.MultiReader(stdErr, stdOut) // final output
	scan := bufio.NewScanner(io.TeeReader(stdPipe, stdOut))
	err = cmdLoad.Start()
	fatalOnError(err)
	go func() {
		// nolint
		for {
			select {
			case <-ctx.Done():
				gpss.Glogger.Info("wait gpkafka load start job timeout")
				startChan <- struct{}{}
			}
		}
	}()
	go func() {
		for scan.Scan() {
			got := scan.Text()
			fmt.Printf("got from pipe: %v\n", got)
			if strings.Contains(got, cmd.MessageGpkafkaJobStarted) {
				startChan <- struct{}{}
			}
		}
	}()
	<-startChan
	return
}

func genMessages(i, lines int) []string {
	messages := make([]string, lines)
	for j := 0; j < lines; j++ {
		messages[j] = fmt.Sprintf("%s_part:%d_line:%d", "test string", i, j)
	}
	return messages
}
