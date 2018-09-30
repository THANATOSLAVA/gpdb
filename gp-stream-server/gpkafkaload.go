// +build gpkafkaload

package main

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/spf13/cobra"
)

func initializeLogger() {
	gplog.InitializeLogging("gpkafkaload", "")
	gplog.SetLogPrefixFunc(kafkaload.GPKafkaLogPrefix)
}

func initializeGlobal() {
	kafkaload.GPKafkaloadPrefix = "gpkafkaload"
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
		SilenceUsage: true,
	}

	rootCmd.AddCommand(kafkaload.LoadCmd)
	rootCmd.AddCommand(kafkaload.CheckCmd)
	rootCmd.AddCommand(kafkaload.VersionCmd)
	rootCmd.Execute()
}
