package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const (
	programNameGpsscli = "gpsscli"
)

// gpsscliCmd represents the gpsscli command
var gpsscliCmd = &cobra.Command{
	Use:   "gpsscli",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
}

func initGpsscliLogger() {
	initLogger(programNameGpsscli)
}

// ExecuteGpsscliCmd executes the gpsscli command
func ExecuteGpsscliCmd() {
	if err := gpsscliCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// GetGpsscliCmd returns gpsscli command for doc
func GetGpsscliCmd() *cobra.Command {
	return gpsscliCmd
}
