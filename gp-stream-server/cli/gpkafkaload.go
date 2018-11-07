package main

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/spf13/cobra"
)

var gpssHost, gpssPort string

func initializeLogger() {
	gplog.InitializeLogging("gpkafkaload", "")
	gplog.SetLogPrefixFunc(kafkaload.GPKafkaLogPrefix)
}

func initializeGlobal() {
	kafkaload.ReceiveSigInt = false
}

func setup() {
	initializeLogger()
	initializeGlobal()
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
	}
	if kafkaload.ReceiveSigInt {
		gplog.Info("Operation is interrupted by user, exit")
	}
	kafkaload.ErrCode = gplog.GetErrorCode()
}

func main() {
	entry()
	os.Exit(kafkaload.ErrCode)
}

func entry() {
	defer tearDown()
	setup()
	var rootCmd = &cobra.Command{
		Use:          "gpkafka",
		Version:      version.VERSION,
		SilenceUsage: true,
	}

	rootCmd.AddCommand(LoadCmd)
	rootCmd.AddCommand(CheckCmd)
	rootCmd.AddCommand(StopCmd)
	rootCmd.AddCommand(StatusCmd)
	rootCmd.Execute()
}
