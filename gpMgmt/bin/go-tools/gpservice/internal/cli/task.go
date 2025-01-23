package cli

import (
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
)

var showEnvFlag bool

func taskCmd() *cobra.Command {
	taskCmd := &cobra.Command{
		Use:   "task",
		Args:  cobra.NoArgs,
		Short: "Greenplum serviceability task scheduler",
		RunE: func(cmd *cobra.Command, args []string) error {
			if showEnvFlag {
				// Print task environment file contents
				err := utils.PrintCurrentTaskEnv()
				if err != nil {
					return err
				}
				return nil
			}
			cmd.Help() // nolint
			return nil
		},
	}

	// Add task shw-env flag
	taskCmd.Flags().BoolVar(&showEnvFlag, "show-env", false, "show current task environment")

	taskCmd.AddCommand(ScheduleTaskCmd())
	taskCmd.AddCommand(ResumeTaskCmd())
	taskCmd.AddCommand(PauseTaskCmd())
	taskCmd.AddCommand(StatusTaskCmd())
	taskCmd.AddCommand(ExportTaskCmd())
	taskCmd.AddCommand(ExecuteTaskCmd())

	return taskCmd
}
