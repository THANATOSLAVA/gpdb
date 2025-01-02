package utils

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/spf13/cobra"
)

func InitializeLogger(cmd *cobra.Command, logdir string, verbose bool) {
	// CommandPath lists the names of the called command and all of its parent commands, so this
	// turns e.g. "gpservice stop" into "gpservice_stop" to generate a unique log file name for each command.
	logName := strings.ReplaceAll(cmd.CommandPath(), " ", "_")
	gplog.InitializeLogging(logName, logdir)
	gplog.SetColorize(true)

	if verbose {
		gplog.SetShellLogPrefixFunc(func(level string) string {
			logTimestamp := operating.System.Now().Format("20060102:15:04:05")
			return fmt.Sprintf("%s [%s]:-", logTimestamp, level)
		})
		gplog.SetVerbosity(gplog.LOGVERBOSE)
	} else {
		gplog.SetShellLogPrefixFunc(gplog.DefaultShortLogPrefixFunc)
		gplog.SetVerbosity(gplog.LOGINFO)
	}

	if cmd.CommandPath() != "gpservice task export" {
		gplog.Verbose("Starting %s with args: %v", cmd.CommandPath(), os.Args[len(strings.Split(cmd.CommandPath(), " ")):])
	}
}

func LogExecCmd(cmd *exec.Cmd) {
	gplog.Verbose("Executing command: %s", cmd.String())
}
