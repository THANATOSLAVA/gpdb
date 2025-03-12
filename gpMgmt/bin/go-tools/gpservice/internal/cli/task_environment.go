package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/greenplum-db/gpdb/gpservice/constants"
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
	configDir := utils.GetServiceTasksEnvironmentConfigPath()
	envContent, err := os.ReadFile(filepath.Join(configDir, constants.TaskEnvironmentConfigFileName))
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
