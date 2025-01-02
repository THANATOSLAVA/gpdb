package utils

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/operating"
)

func InitializeLogger(cmd *cobra.Command, logdir string, verbose bool) {
	// CommandPath lists the names of the called command and all of its parent commands, so this
	// turns e.g. "gpservice stop" into "gpservice_stop" to generate a unique log file name for each command.
	logName := strings.ReplaceAll(cmd.CommandPath(), " ", "_")
	gplog.InitializeLogging(logName, logdir)
	gplog.SetColorize(true)
	gplog.SetUseQuotes(true)
	gplog.SetIncludeErrorCode(true)

	logPrefixFunc := func(level string) string {
		prefixFormatStr := "%s,%q,p%06d,%q,%q,%q," // TIMESTAMP,USERNAME,PID,RUN_ID,PROGRAMNAME,HOSTNAME,LOGLEVEL
		logTimestamp := operating.System.Now().Format("2006-01-02 15:04:05.999999 MST")
		currentUser, _ := operating.System.CurrentUser()
		user := currentUser.Username
		host, _ := operating.System.Hostname()
		pid := operating.System.Getpid()
		prefix := fmt.Sprintf(prefixFormatStr, logTimestamp, user, pid, cmd.Root().Name(), host, level)
		return prefix
	}

	gplog.SetLogPrefixFunc(logPrefixFunc)

	gplog.SetLogPostfixFunc(func() string {
		pc, file, line, ok := runtime.Caller(3)
		if !ok {
			return ""
		}
		details := strings.Split(runtime.FuncForPC(pc).Name(), ".")
		functionName := details[len(details)-1]
		return fmt.Sprintf(",%q,%q,%d,", functionName, filepath.Base(file), line)
	})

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
