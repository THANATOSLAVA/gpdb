package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/spf13/cobra"
)

var qeof bool
var verbose bool
var forceResetEarliest bool
var forceResetLatest bool
var forceResetTimestamp string
var logDir string

var gpssHost string
var gpssPortInt32 int32
var receiveSigInt bool
var errCode int
var gpkafkaFlag []string

func initializeLogger() {
	gplog.InitializeLogging("gpkafka", logDir)
	gplog.SetLogPrefixFunc(
		func(level string) string {
			logTimestamp := operating.System.Now().Format("20060102:15:04:05.000")
			return fmt.Sprintf("%s %s", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpkafka"), level))
		})
	if verbose {
		gplog.SetVerbosity(gplog.LOGDEBUG)
	}
}

func parseRootFlag() {
	if logDir != "" {
		gpkafkaFlag = append(gpkafkaFlag, "--log-dir")
		gpkafkaFlag = append(gpkafkaFlag, logDir)
	}
}

func setup() {
	initializeLogger()
	parseRootFlag()
	receiveSigInt = false
	errCode = 0
	gpssHost = "127.0.0.1"
	gpssPortInt32 = 5000
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
	}
	if receiveSigInt {
		gplog.Info("Operation is interrupted by user")
	}
	errCode = gplog.GetErrorCode()
}

func main() {
	entry()
	gplog.Info("Exit code: %d", errCode)
	os.Exit(errCode)
}

var rootCmd = &cobra.Command{
	Use:          "gpkafka",
	Version:      version.Version,
	SilenceUsage: true,
}

func entry() {
	defer tearDown()
	rootCmd.AddCommand(LoadCmd)
	rootCmd.AddCommand(CheckCmd)
	rootCmd.Execute()
}
func init() {
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "enable debug log")
	rootCmd.PersistentFlags().StringVarP(&logDir, "log-dir", "l", "", "gpkafka log directory")
}

func startGpss(args []string) (*os.Process, error) {
	addr := fmt.Sprintf("%v:%v", gpssHost, gpssPortInt32)
	//Make sure no gpss is running and the port is available
	conn, err := net.Dial("tcp", addr)
	if err == nil {
		conn.Close()
		return nil, fmt.Errorf("%s is already in use", addr)
	}
	gpssCmd := exec.Command("gpss", args...)
	gpssCmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	err = gpssCmd.Start()
	if err != nil {
		return nil, util.ErrWrap(err, "Fail to run gpss")
	}
	//wait until gpss is listening on port
	gplog.Debug("Starting GPSS...")
	for {
		conn, err = net.Dial("tcp", addr)
		if err == nil {
			conn.Close()
			break
		}
	}
	gplog.Debug("start gpss done, pid: %v", gpssCmd.Process.Pid)
	return gpssCmd.Process, nil
}

func runGpsscliCommand(args []string) (string, error) {
	command := exec.Command("gpsscli", args...)
	command.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	output, err := command.CombinedOutput()
	gplog.Debug(string(output))
	return string(output), err
}
