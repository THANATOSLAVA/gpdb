package cmd

import (
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/spf13/cobra"
)

// gpkafkaCmd represents the gpkafka command
var gpkafkaCmd = &cobra.Command{
	Use:   "gpkafka",
	Short: "gpkafka is a quick start for a kafka load job",
	Long: `gpkafka combines commands of gpsscli to start a kafka load job quickly
and will be discarded in the future, you should use gpsscli commands instead.`,
	Hidden:  true,
	Version: cmdcommon.CurrentVersion,
}

// ExecuteGpkafkaCmd executes the gpkafka command.
func ExecuteGpkafkaCmd() {
	if err := gpkafkaCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(cmdcommon.InternalError)
	}
}

// GetGpkafkaCmd returns the gpkafka command just for doc.
func GetGpkafkaCmd() *cobra.Command {
	return gpkafkaCmd
}

func initGpkafkaLogger(backendLevel, frontendLevel string) {
	if "" == backendLevel {
		backendLevel = gpss.LogLevelDebug
	}
	if "" == frontendLevel {
		frontendLevel = gpss.LogLevelInfo
	}
	logOption := &services.LoggerOption{
		ProgramName:            gpss.ProgramNameGpkafka,
		Dir:                    cmdcommon.LogDir,
		BackendLevel:           backendLevel,
		FrontendLevel:          frontendLevel,
		EnableFrontendCSVLog:   cmdcommon.CSVLog,
		EnableFrontendLogColor: cmdcommon.EnableLogColor,
		IncludeFields:          true,
		Header:                 services.LogHeaderWithJobId,
	}
	gpkafkaLogger, err := services.NewLogger(logOption)
	cmdcommon.CheckErrAndLogExit(err, "initGpkafkaLogger failed")
	gpss.InitGlobalLogger(gpkafkaLogger)
}

func init() {
	rootCmdFlags := cmdcommon.GetRootCmdFlags()
	gpkafkaCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
}
