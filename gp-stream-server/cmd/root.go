/*
Package cmd represents the entry commands of all gpss features
*/
package cmd

import (
	"fmt"
	"os"
	"sync"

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
	csvLog           bool
	enableLogColor   bool
)

// exit code for commands
const (
	success int = iota
	internalError
	rpcError
	jobError
)

func initRootCmdFlags() {
	rootCmdFlagsInit.Do(func() {
		rootCmd.PersistentFlags().BoolVar(&verbose, FlagNameVerbose.String(), false, "enable debug log")
		rootCmd.PersistentFlags().StringVarP(&logDir, FlagNameLogDir.String(), "l", "", "log directory, default is $HOME/gpAdminLogs")
		rootCmd.PersistentFlags().BoolVar(&csvLog, FlagNameCSVLog.String(), false, "enable csv log formatter in frontend log")
		rootCmd.PersistentFlags().BoolVar(&enableLogColor, FlagNameColor.String(), false, "enable log colors. if --csv-log is true, will ignore  --color option")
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
		logAndExit(msg+", err: %v\n", err)
	}
}

// logAndExit log and call os.Exit(internalError).
func logAndExit(format string, v ...interface{}) {
	fmt.Printf(format, v...)
	os.Exit(internalError)
}
