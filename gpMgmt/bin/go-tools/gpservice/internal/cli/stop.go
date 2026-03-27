package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

func StopCmd() *cobra.Command {
	var stopHub, stopAgent bool

	stopCmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop hub and agent services",
		Args:  cobra.NoArgs,
		Example: `Stop the hub and agent services
$ gpservice stop

To stop only the hub service
$ gpservice stop --hub

To stop only the agent service
$ gpservice stop --agent
`,
		Run: func(cmd *cobra.Command, args []string) {
			err := runStopCmd(stopHub, stopAgent)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	stopCmd.Flags().BoolVar(&stopHub, "hub", false, "Stop only the hub service")
	stopCmd.Flags().BoolVar(&stopAgent, "agent", false, "Stop only the agent service. Hub service should already be running")

	return stopCmd
}

func runStopCmd(stopHub, stopAgent bool) error {
	if stopHub {
		return stopHubService(serviceConfig)
	} else if stopAgent {
		return stopAgentService(serviceConfig)
	} else {
		return StopServices(serviceConfig)
	}
}

func stopHubService(conf *gpservice_config.Config) error {
	client, err := gpservice_config.ConnectToHub(conf)
	if err != nil {
		return err
	}

	_, err = client.Stop(context.Background(), &idl.StopHubRequest{})
	// Ignore a "hub already stopped" error
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			return utils.NewHelpErr(fmt.Errorf("hub service is unavailable. The services may already be stopped err: %w", err), "Confirm if the hub service is running. Check logs for more details")
		}
		return fmt.Errorf("failed to stop hub service: %w", err)
	}

	// Wait until the hub server is completely shut down
	errMessage := "hub service did not stop in time"
	condition := func() bool {
		return !platformVar.IsHubServiceActive(conf.ServiceName)
	}
	err = utils.WaitForCondition(condition, errMessage, 100*time.Millisecond, 5*time.Second)
	if err != nil {
		return err
	}

	gplog.Info("Hub service stopped successfully")
	return nil
}

func stopAgentService(conf *gpservice_config.Config) error {
	client, err := gpservice_config.ConnectToHub(conf)
	if err != nil {
		return err
	}

	_, err = client.StopAgents(context.Background(), &idl.StopAgentsRequest{})
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			gplog.Debug("Connection error when stopping agents from hub service: %v", err)
			return utils.NewHelpErr(fmt.Errorf("hub service is unavailable. The services may already be stopped err: %w", err), "Confirm if the hub service is running. Check logs for more details")
		}
		return fmt.Errorf("failed to stop agent service: %w", err)
	}

	gplog.Info("Agent service stopped successfully")
	return nil
}

func StopServices(conf *gpservice_config.Config) error {
	err := stopAgentService(conf)
	if err != nil {
		if !utils.IsGrpcServerUnavailableErr(errors.Unwrap(err)) {
			return err
		}
		gplog.Debug("No active agent services found to stop: %v", err)
	}

	err = stopHubService(conf)
	if err != nil {
		return err
	}

	return nil
}
