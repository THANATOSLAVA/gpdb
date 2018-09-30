package kafkaload

import (
	"errors"
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	"github.com/pivotal/gp-stream-server/utils/dbgserver"
	"github.com/spf13/cobra"
)

var quitAtEOF bool
var verbose bool
var forceResetEarliest bool
var forceResetLatest bool
var LoadCmd = &cobra.Command{
	Use:   "load [config file]",
	Short: "Load data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("load needs one config file for command")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		if DebugPort > 0 {
			dbgserver.StartDebugServer(DebugPort)
		}
		if verbose {
			gplog.SetVerbosity(gplog.LOGDEBUG)
		}

		configFile := args[0]
		config := ParseConfig(configFile)
		job := NewJob(config, quitAtEOF)
		job.handleSignal()
		pidFile := fmt.Sprintf("/tmp/gpkafka.%d", os.Getpid())
		_, err := os.OpenFile(pidFile, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0666)
		gplog.FatalOnError(err, "failed to create pid file")
		defer os.Remove(pidFile)
		job.Start()
	},
}

func init() {
	LoadCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable debug log")
	LoadCmd.PersistentFlags().BoolVar(&quitAtEOF, "quit-at-eof", false, "gpkafka load will quit after reading kafka EOF")
	LoadCmd.PersistentFlags().IntVar(&DebugPort, "debug-port", 0, "enable pprof debug server at specified port")
	LoadCmd.PersistentFlags().BoolVar(&forceResetEarliest, "force-reset-earliest", false, "gpkafka load will continue to load from earliest available message")
	LoadCmd.PersistentFlags().BoolVar(&forceResetLatest, "force-reset-latest", false, "gpkafka load will continue to load from new messages")
}
