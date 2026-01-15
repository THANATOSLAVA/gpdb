package cli

import (
	_ "github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

func DeleteCmd() *cobra.Command {
	deleteCmd := &cobra.Command{
		Use:   "delete",
		Short: "de-register services and cleanup related files",
		Run: func(cmd *cobra.Command, args []string) {
			err := DeleteServices(serviceConfig)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}
	return deleteCmd
}

func DeleteServices(conf *gpservice_config.Config) error {
	// stop services if running, else ignore the error
	err := StopServices(conf)
	if err != nil {
		gplog.Debug("stop services returned error:%v. Probably already stopped", err)
	}

	err = platformVar.RemoveHubService(conf.ServiceName)
	if err != nil {
		return err
	}
	gplog.Info("Successfully deleted hub service")

	//#ENABLE_AGENTS: This code will not be executed on 6x,
	//but needs to be enabled when agents are enabled
	//err = platform.RemoveAgentService(conf.ServiceName, conf.Hostnames)
	//if err != nil {
	//	return err
	//}
	//gplog.Info("Successfully deleted agent service")

	// remove gpservice.conf from hub and agents using ssh
	err = conf.Remove()
	if err != nil {
		gplog.Warn("%s\nTo avoid unexpected behaviour try manually removing the service conf file if exists", err)
	}

	return nil
}
