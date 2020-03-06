/*
Package cmd represents the entry commands of all gpss features
*/
package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// rootCmd is just used to parse common flags
var rootCmd = &cobra.Command{}

var (
	rootCmdFlagsInit sync.Once
	currentVersion   = version.Version
	logDir           string
	verbose          bool
)

func initLogger(programName string) {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, syscall.SIGUSR2)
	go func() {
		for sig := range sigChannel {
			switch sig {
			case syscall.SIGUSR2:
				rts := operating.System.Now().Format("20060102:15:04:05.000")
				fmt.Printf("%s log file rotate at %s\r\n", programName, rts)
				gplog.ReinitializeLogging(programName, logDir)
				gplog.Info("Set %s log file rotate at %s\n", programName, rts)
			default:
			}
		}
	}()
	gplog.InitializeLogging(programName, logDir)
}

func initRootCmdFlags() {
	rootCmdFlagsInit.Do(func() {
		rootCmd.PersistentFlags().BoolVar(&verbose, FlagNameVerbose.String(), false, "enable debug log")
		rootCmd.PersistentFlags().StringVarP(&logDir, FlagNameLogDir.String(), "l", "", "log directory, default is $HOME/gpAdminLogs")
	})
}

func getRootCmdFlags() *pflag.FlagSet {
	initRootCmdFlags()
	return rootCmd.PersistentFlags()
}

// getCmdFlagNames returns flag names of a command.
func getCmdFlagNames(command *cobra.Command, preHookFn func()) (names map[string]bool) {
	preHookFn()
	names = make(map[string]bool)
	fn := func(flag *pflag.Flag) {
		names["--"+flag.Name] = true
	}

	// it's need to call this function, see https://github.com/spf13/cobra/issues/961
	command.LocalFlags()

	command.Flags().VisitAll(fn)
	return names
}

func checkErrAndLogExit(err error, msg string) {
	if nil != err {
		logAndExit(msg+", err: %v", err)
	}
}

// logAndExit log and call os.Exit(2).
func logAndExit(format string, v ...interface{}) {
	gplog.Error(format, v...)
	os.Exit(2)
}
