package cli

import (
	"github.com/spf13/cobra"
)

func taskCmd() *cobra.Command {
	taskCmd := &cobra.Command{
		Use:   "task",
		Args:  cobra.NoArgs,
		Short: "Greenplum serviceability task scheduler",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.Help() // nolint
			return nil
		},
	}

	taskCmd.AddCommand(ScheduleTaskCmd())
	taskCmd.AddCommand(ResumeTaskCmd())
	taskCmd.AddCommand(PauseTaskCmd())
	taskCmd.AddCommand(StatusTaskCmd())
	taskCmd.AddCommand(ExportTaskCmd())
	taskCmd.AddCommand(ExecuteTaskCmd())
	taskCmd.AddCommand(EnvironmentTaskCmd())

	return taskCmd
}
