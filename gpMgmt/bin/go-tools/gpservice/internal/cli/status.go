package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
)

func StatusCmd() *cobra.Command {
	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Display status of hub service",
		Args:  cobra.NoArgs,
		Example: `To display the status of hub service
$ gpservice status
`,
		Run: func(cmd *cobra.Command, args []string) {
			err := runStatusCmd()
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	return statusCmd
}

func runStatusCmd() error {
	var statuses []*idl.ServiceStatus

	hubStatus, err := getHubStatus(serviceConfig)
	if err != nil {
		return err
	}
	statuses = append(statuses, hubStatus...)
	if hubStatus[0].Status == "not running" {
		displayServiceStatus(os.Stdout, statuses)
		fmt.Println("Agents: Not able to get Agents Status when Hub service is down")
		return nil
	}

	//#ENABLE_AGENTS: This code will not be executed on 6x,
	//but needs to be enabled when agents are enabled
	//agentStatus, err := getAgentStatus(serviceConfig)
	//if err != nil {
	//	displayServiceStatus(os.Stdout, statuses)
	//	return err
	//}
	//statuses = append(statuses, agentStatus...)

	displayServiceStatus(os.Stdout, statuses)

	return nil
}

func getHubStatus(conf *gpservice_config.Config) ([]*idl.ServiceStatus, error) {
	message, err := platformVar.GetServiceStatusMessage(fmt.Sprintf("%s_hub", conf.ServiceName))
	if err != nil {
		return nil, err
	}

	status := platformVar.ParseServiceStatusMessage(message)
	status.Host, _ = utils.System.GetHostName()
	status.Role = "Hub"

	return []*idl.ServiceStatus{&status}, nil
}

func getAgentStatus(conf *gpservice_config.Config) ([]*idl.ServiceStatus, error) {
	client, err := gpservice_config.ConnectToHub(conf)
	if err != nil {
		return nil, err
	}

	reply, err := client.StatusAgents(context.Background(), &idl.StatusAgentsRequest{})
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			return nil, utils.NewHelpErr(fmt.Errorf("failed to get agent status: %w", utils.FormatGrpcError(err)), "Hub service must be running to get the agent status. If it is not, start the services using the 'gpservice start' command.")
		}
		return nil, err
	}

	return reply.Statuses, nil
}

func displayServiceStatus(outfile io.Writer, statuses []*idl.ServiceStatus) {
	w := new(tabwriter.Writer)
	w.Init(outfile, 10, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ROLE\tHOST\tSTATUS\tPID\tUPTIME")

	var unknownAgents = false
	for _, s := range statuses {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\n", s.Role, s.Host, s.Status, s.Pid, s.Uptime)
		if s.Status == "Unknown" {
			unknownAgents = true
		}
	}
	if unknownAgents {
		_, _ = fmt.Fprintln(w, "Note: Some agents can't be reached at the moment hence status shown as Unknown. Retry after some time. Check logs for more details.")
	}
	_ = w.Flush()
}
