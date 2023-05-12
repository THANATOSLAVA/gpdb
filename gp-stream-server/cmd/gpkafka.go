package cmd

import (
	"fmt"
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
	Version: currentVersion,
}

// ExecuteGpkafkaCmd executes the gpkafka command.
func ExecuteGpkafkaCmd() {
	if err := gpkafkaCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(internalError)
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
		Dir:                    logDir,
		BackendLevel:           backendLevel,
		FrontendLevel:          frontendLevel,
		EnableFrontendCSVLog:   csvLog,
		EnableFrontendLogColor: enableLogColor,
		IncludeFields:          true,
		Header:                 services.LogHeaderWithJobId,
	}
	gpkafkaLogger, err := services.NewLogger(logOption)
	checkErrAndLogExit(err, "initGpkafkaLogger failed")
	gpss.InitGlobalLogger(gpkafkaLogger)
}

func init() {
	rootCmdFlags := getRootCmdFlags()
	gpkafkaCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
}
