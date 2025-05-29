package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

func EnvironmentTaskCmd() *cobra.Command {
	executeCmd := &cobra.Command{
		Use:   "environment",
		Short: "Display the current task environment",
		Args:  cobra.NoArgs,
		Example: `Display the current task environment
$ gpservice task environment
`,
		Run: func(cmd *cobra.Command, args []string) {
			defer func() {
				if recoverErr := recover(); recoverErr != nil {
					utils.LogPanicErrorAndExit(recoverErr, 1)
				}
			}()

			err := DoShowTaskEnvironment()
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}
	return executeCmd
}

// DoShowTaskEnvironment prints current task environment from the task environment config file
func DoShowTaskEnvironment() error {
	configFile, err := task_utils.GetServiceTaskEnvFile()
	if err != nil {
		return err
	}
	envContent, err := os.ReadFile(configFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			gplog.Info("No environment is set for task scheduler currently. The file will be created when scheduling task")
			return nil
		}
		return fmt.Errorf("failed to open task environment configuration file: %w", err)
	}
	gplog.Info("Current environment variables in config file:\n%s", string(envContent))
	return nil
}
