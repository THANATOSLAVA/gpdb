package cmd

import (
	"fmt"
	"sync"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	submitCmdFlagsInit sync.Once
	jobName            string
	jobIDOnly          bool
	force              bool
)

// submitCmd represents the submit command
var submitCmd = &cobra.Command{
	Use:   "submit",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("submit called")
		// TODO move cli here
	},
}

func init() {
	gpsscliCmd.AddCommand(submitCmd)
	initSubmitCmdFlags()
}

func getSubmitCmdFlags() *pflag.FlagSet {
	initSubmitCmdFlags()
	return submitCmd.PersistentFlags()
}

func initSubmitCmdFlags() {
	submitCmdFlagsInit.Do(func() {
		submitCmd.PersistentFlags().StringVar(&jobName, FlagNameJobName.String(), "", "job's name")
		submitCmd.PersistentFlags().BoolVar(&jobIDOnly, FlagNameJobIDOnly.String(), false, "Only print job ID on success")
		submitCmd.PersistentFlags().MarkHidden("id-only")
		submitCmd.PersistentFlags().BoolVarP(&force, FlagNameForce.String(), "f", false, "force load config when submitting a job which is already running")
	})
}
