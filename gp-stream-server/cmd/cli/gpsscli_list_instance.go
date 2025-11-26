package cli

import (
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"sort"
	"strings"
	"time"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

type ClusterRole int

func (cr ClusterRole) String() string {
	switch cr {
	case 0:
		return "coordinator"
	case 1:
		return "worker"
	}
	return "unknown"
}

var listInstanceCmd = &cobra.Command{
	Use:     "instance",
	Aliases: []string{"instances"},
	Short:   "list gpss cluster instances",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return errListInvalidArgs
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := api.NewClusterManagementClient(conn)
		req := &api.ListInstanceRequest{}
		res, err := client.ListInstances(context.Background(), req)
		cmdcommon.CheckErrAndLogExit(err, "list instance failed")
		header := fmt.Sprintf("%-18s %-12s %-32s %-64s %-16s %-8s %-16s",
			"ClusterId", "Id", "Host", "Port", "Role", "Jobs", "Age")
		fmt.Println(header)

		instances := res.GetInstances()
		sort.Slice(instances, func(i, j int) bool {
			return instances[i].Id < instances[j].Id
		})
		for _, instance := range instances {
			var (
				id           = instance.Id
				role         = ClusterRole(instance.Role)
				age          = time.Duration(instance.Age * int64(time.Second))
				portsBuilder strings.Builder
				ports        string
			)
			if len(id) > 8 {
				id = id[:8]
			}
			if instance.Port != 0 {
				portsBuilder.WriteString(fmt.Sprintf("%d[grpc],", instance.Port))
			}
			if instance.GpfdistPort != 0 {
				portsBuilder.WriteString(fmt.Sprintf("%d[gpfdist],", instance.GpfdistPort))
			}
			if instance.ClusterPort != 0 {
				portsBuilder.WriteString(fmt.Sprintf("%d[cluster],", instance.ClusterPort))
			}
			if instance.DebugPort != 0 {
				portsBuilder.WriteString(fmt.Sprintf("%d[debug],", instance.DebugPort))
			}
			ports = portsBuilder.String()
			if len(ports) > 1 {
				ports = ports[:len(ports)-1]
			}
			fmt.Printf("%-18s %-12s %-32s %-64s %-16s %-8d %-16s\n",
				instance.ClusterId, id, instance.Host, ports, role, instance.JobCount, age)
		}
	},
}

func init() {
	listCmd.AddCommand(listInstanceCmd)
}
