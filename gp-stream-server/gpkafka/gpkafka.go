package main

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/spf13/cobra"
)

var qeof bool
var verbose bool
var forceResetEarliest bool
var forceResetLatest bool
var logDir string

var gpssHost, gpssPort string
var receiveSigInt bool
var errCode int
var gpkafkaFlag []string

func initializeLogger() {
	gplog.InitializeLogging("gpkafka", logDir)
	gplog.SetLogPrefixFunc(kafkaload.GPKafkaLogPrefix)
}

func setup() {
	initializeLogger()
	receiveSigInt = false
	errCode = 0
	gpssHost = "127.0.0.1"
	gpssPort = "5000"
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
	}
	if receiveSigInt {
		gplog.Info("Operation is interrupted by user, exit")
	}
	errCode = gplog.GetErrorCode()
}

func main() {
	entry()
	os.Exit(errCode)
}

var rootCmd = &cobra.Command{
	Use:          "gpkafka",
	Version:      version.VERSION,
	SilenceUsage: true,
}

func entry() {
	defer tearDown()
	if verbose {
		gpkafkaFlag = append(gpkafkaFlag, "--verbose")
	}
	if logDir != "" {
		gpkafkaFlag = append(gpkafkaFlag, "--log-dir")
		gpkafkaFlag = append(gpkafkaFlag, logDir)
	}
	rootCmd.AddCommand(LoadCmd)
	rootCmd.Execute()
}
func init() {
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "enable debug log")
	rootCmd.PersistentFlags().StringVarP(&logDir, "log-dir", "l", "", "gpkafka log directory")
}
