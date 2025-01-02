package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	config "github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/ui"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

func ExecuteTaskCmd() *cobra.Command {
	var nameFlag string

	executeCmd := &cobra.Command{
		Use:   "execute",
		Short: "Instantly execute the configured gpservice task",
		Args:  cobra.NoArgs,
		Example: `Executes the configured 'sample_task1' and displays the execution status'
$ gpservice task execute --name sample_task1
`,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case nameFlag == "":
				return errors.New("missing required argument '--name'")
			}
			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			defer func() {
				if recoverErr := recover(); recoverErr != nil {
					utils.LogPanicErrorAndExit(recoverErr, 1)
				}
			}()

			err := DoExecuteTasks(cmd, nameFlag)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	executeCmd.Flags().StringVar(&nameFlag, "name", "",
		`Specify the single task name that needs to be executed instantly.`)
	executeCmd.MarkFlagRequired("name") //nolint

	return executeCmd
}

func DoExecuteTasks(cmd *cobra.Command, nameFlag string) error {
	gplog.Verbose("Starting to instantly execute the configured tasks")

	// validation
	err := doExecuteValidation(cmd, nameFlag)
	if err != nil {
		return err
	}

	// Handle the signal
	ctx, cancel := context.WithCancel(context.Background())
	ctrl := ui.NewStreamController()
	defer cancel()

	program.SetSignalHandler(ctrl, cancel)

	// execute the given task
	err = DoCallExecuteTaskRPC(nameFlag, ctx, ctrl)
	if err != nil {
		return err
	}

	return nil
}

func doExecuteValidation(cmd *cobra.Command, nameFlag string) error {
	err := DoCommonValidation([]string{nameFlag})
	if err != nil {
		return err
	}

	// Bail out early if gpservice is not running.
	isServiceRunning := config.IsGPServiceRunning(serviceConfig)
	if !isServiceRunning {
		return errors.New("gpservice is not running. Please run \"gpservice start\" to start the service and re-run this command")
	}

	return nil
}

func DoCallExecuteTaskRPC(task string, ctx context.Context, ctrl *ui.StreamController) error {
	gplog.Info("Executing gpservice task '%s'", task)

	client, err := gpservice_config.ConnectToHub(serviceConfig)
	if err != nil {
		return fmt.Errorf("connecting to gpservice failed with error: %w", err)
	}

	stream, err := client.DispatchInstantTasks(ctx, &idl.DispatchInstantTasksRequest{Task: task})
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			return utils.NewHelpErr(fmt.Errorf("failed to call DispatchInstantTasks rpc: %w", err),
				"gpservice must be running to execute task. If it is not, start the services using the 'gpservice start' command")
		}
		return fmt.Errorf("execute tasks RPC failed with error :%w", err)
	}

	gplog.Verbose("Started streaming task execution status")

	err = ui.ParseStreamResponse(stream, ctrl)
	if err != nil {
		if err.Error() == context.Canceled.Error() {
			if errors.Is(ctx.Err(), context.Canceled) {
				gplog.Info("Successfully interrupted the execute command")
				return nil
			}
		}
		return err
	}

	if program.IsTerminationRequested() {
		gplog.Info("Not able to stop the current execution as it has been completed")
	}

	gplog.Verbose("Ended stream for task execution status")
	return nil
}
