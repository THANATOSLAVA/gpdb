/*
Package common represents the entry commands of all gpss features
*/
package common

import (
	"fmt"
	"os"
	"sync"

	"github.com/pivotal/gp-stream-server/version"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// RootCmd is just used to parse common flags
var RootCmd = &cobra.Command{}

var (
	rootCmdFlagsInit sync.Once
	CurrentVersion   = version.Version
	LogDir           string
	Verbose          bool
	CSVLog           bool
	EnableLogColor   bool
)

// exit code for commands
const (
	Success int = iota
	InternalError
	RpcError
	JobError
)

const (
	// TestFlagGpss is for black box test binary
	TestFlagGpss = "gpss-args"
)

func InitRootCmdFlags() {
	rootCmdFlagsInit.Do(func() {
		RootCmd.PersistentFlags().BoolVar(&Verbose, FlagNameVerbose.String(), false, "enable debug log")
		RootCmd.PersistentFlags().StringVarP(&LogDir, FlagNameLogDir.String(), "l", "", "log directory, default is $HOME/gpAdminLogs")
		RootCmd.PersistentFlags().BoolVar(&CSVLog, FlagNameCSVLog.String(), false, "enable csv log formatter in frontend log")
		RootCmd.PersistentFlags().BoolVar(&EnableLogColor, FlagNameColor.String(), false, "enable log colors. if --csv-log is true, will ignore  --color option")
	})
}

func GetRootCmdFlags() *pflag.FlagSet {
	InitRootCmdFlags()
	return RootCmd.PersistentFlags()
}

// GetCmdFlagNames returns flag names of a command.
func GetCmdFlagNames(command *cobra.Command, preHookFn func()) (names map[string]bool) {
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

func CheckErrAndLogExit(err error, msg string) {
	if nil != err {
		LogAndExit(msg+", err: %v\n", err)
	}
}

// LogAndExit log and call os.Exit(internalError).
func LogAndExit(format string, v ...interface{}) {
	fmt.Printf(format, v...)
	os.Exit(InternalError)
}
