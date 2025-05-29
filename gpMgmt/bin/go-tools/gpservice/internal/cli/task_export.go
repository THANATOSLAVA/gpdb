package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

func ExportTaskCmd() *cobra.Command {
	exportCmd := &cobra.Command{
		Use:   "export",
		Short: "Display current gpservice tasks configuration in yaml format",
		Args:  cobra.NoArgs,
		Example: `To display the current task configuration run below command
$ gpservice task export`,
		Run: func(cmd *cobra.Command, args []string) {
			defer func() {
				if recoverErr := recover(); recoverErr != nil {
					utils.LogPanicErrorAndExit(recoverErr, 1)
				}
			}()

			err := DoExportTaskConfig(cmd, args)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	return exportCmd
}

func DoExportTaskConfig(cmd *cobra.Command, args []string) error {
	gplog.Verbose("Loading the current gpservice tasks configuration contents")

	// validation
	err := doExportValidation()
	if err != nil {
		return err
	}

	// Try to fetch the task configuration from gRPC server
	result, err := DoCallExportTaskConfigRPC()
	if err != nil {
		// Get the configuration locally if server is not running
		displayOfflineTaskConfig()
		return nil
	}

	fmt.Println(result.TaskConfigInYaml)

	return nil
}

func doExportValidation() error {
	// bail out if task is not configured
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}
	isFileExists := utils.System.FileExistsAndIsReadable(taskConfigFile)
	if !isFileExists {
		return errors.New("no tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks")
	}

	return nil
}

func displayOfflineTaskConfig() {
	gplog.Verbose("fetching the task configuration content in offline mode")
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		gplog.Error("failed to get task configuration file: %v", err)
		return
	}

	taskYamlConfigStr, err := utils.System.ReadFile(taskConfigFile)
	if err != nil {
		gplog.Error("failed to read task configuration file: %v", err)
		return
	}

	gplog.Verbose("Successfully fetched the current task configuration content in offline mode")

	fmt.Println(string(taskYamlConfigStr))
}

func DoCallExportTaskConfigRPC() (*idl.ExportTasksReply, error) {
	gplog.Verbose("Getting the task configuration content from gpservice server")

	client, err := gpservice_config.ConnectToHub(serviceConfig)
	if err != nil {
		return nil, fmt.Errorf("connecting to gpservice failed with error: %w", err)
	}

	result, err := client.ExportTasks(context.Background(), &idl.ExportTasksRequest{})
	if err != nil {
		return nil, err
	}

	gplog.Verbose("Successfully fetched the current task configuration content from gpservice")
	return result, nil
}
