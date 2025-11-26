package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

var errListInvalidArgs = errors.New("invalid args for list command")

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List gpss jobs or gpss cluster instances",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return errListInvalidArgs
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		// treat job as default command, that is, gpsscli list == gpsscli list job
		listJobCmd.Run(listJobCmd, args)
	},
}

func init() {
	gpsscliCmd.AddCommand(listCmd)
}
