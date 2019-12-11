package main

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/spf13/cobra"
)

var qeof bool
var verbose bool
var forceResetEarliest bool
var forceResetLatest bool
var gpssHost, gpssPort string
var logDir string
var jobName string
var noReuse bool
var randomExt bool
var forceResetTimestamp string
var enablePartition bool
var forceLoad bool

func setup() {
	gplog.InitializeLogging("gpsscli", logDir)
	gplog.SetLogPrefixFunc(
		func(level string) string {
			logTimestamp := operating.System.Now().Format("20060102:15:04:05.000")
			return fmt.Sprintf("%s %s", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpsscli"), level))
		})
	if verbose {
		gplog.SetVerbosity(gplog.LOGDEBUG)
	}
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
	}
}

func main() {
	entry()
	os.Exit(gplog.GetErrorCode())
}

var rootCmd = &cobra.Command{
	Use:          "gpsscli",
	Version:      version.Version,
	SilenceUsage: true,
}

func entry() {
	defer tearDown()

	rootCmd.AddCommand(SubmitCmd)
	rootCmd.AddCommand(StartCmd)
	rootCmd.AddCommand(HistoryCmd)
	rootCmd.AddCommand(StopCmd)
	rootCmd.AddCommand(WaitCmd)
	rootCmd.AddCommand(StatusCmd)
	rootCmd.AddCommand(ListCmd)
	rootCmd.AddCommand(RemoveCmd)
	rootCmd.AddCommand(ProgressCmd)
	rootCmd.AddCommand(LoadCmd)
	rootCmd.Execute()
}
func init() {
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "enable debug log")
	rootCmd.PersistentFlags().StringVar(&gpssHost, "gpss-host", "127.0.0.1", "gpss host address")
	rootCmd.PersistentFlags().StringVar(&gpssPort, "gpss-port", "5000", "gpss host port")
	rootCmd.PersistentFlags().StringVarP(&logDir, "log-dir", "l", "", "gpsscli log directory")
}
