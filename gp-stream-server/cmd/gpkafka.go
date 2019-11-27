package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const (
	// ProgramNameGpkafka is gpkafka
	ProgramNameGpkafka = "gpkafka"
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

func initGpkafkaLogger() {
	initLogger(ProgramNameGpkafka)
}

// ExecuteGpkafkaCmd executes the gpkafka command.
func ExecuteGpkafkaCmd() {
	if err := gpkafkaCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// GetGpkafkaCmd returns the gpkafka command just for doc.
func GetGpkafkaCmd() *cobra.Command {
	return gpkafkaCmd
}

func init() {
	rootCmdFlags := getRootCmdFlags()
	gpkafkaCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
}
