package cli

import (
	"errors"
	"fmt"
	"os"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"

	config "github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
)

var (
	serviceConfig *config.Config
	verbose       bool
)

func RootCommand() *cobra.Command {
	root := &cobra.Command{
		Use: "gpservice",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			var err error

			// gpservice configuration is created after the init command
			if cmd.Name() == "init" {
				if logDir == "" {
					logDir, _ = greenplum.GetDefaultLogDir()
				}

				utils.InitializeLogger(cmd, logDir, verbose)

				IsConfigured := config.CheckGpServiceIsConfigured()
				if IsConfigured {
					Conf, err := config.Read()
					if err != nil {
						gplog.Error("%s", err)
						os.Exit(1)
					}
					IsGpserviceRunning := config.IsGPServiceRunning(Conf)
					if IsGpserviceRunning {
						gplog.Error("Service is already configured and running. run `gpservice stop` to reconfigure")
						os.Exit(1)
					}

					gplog.Warn("Service is already configured. reconfiguring existing service.")
				}

				return
			}

			serviceConfig, err = config.Read()
			if err != nil {
				fmt.Println(err)
				if errors.Is(err, os.ErrNotExist) {
					fmt.Println("\ngpservice is not initialized. Execute the 'gpservice init' command to initialise the services")
				}
				os.Exit(1)
			}

			utils.InitializeLogger(cmd, serviceConfig.LogDir, verbose)

			if cmd.Name() == "start" && config.IsGPServiceRunning(serviceConfig) {
				gplog.Info("Service is already running. run `gpservice status` to see status of services")
				os.Exit(0)
			}
		}}

	root.PersistentFlags().BoolVar(&verbose, "verbose", false, `Provide verbose output`)

	root.CompletionOptions.DisableDefaultCmd = true

	root.PersistentFlags().Bool("show-env", false, "prints current tasks environment")

	root.AddCommand(
		AgentCmd(),
		InitCmd(),
		HubCmd(),
		StartCmd(),
		StatusCmd(),
		StopCmd(),
		DeleteCmd(),
		taskCmd(),
	)

	return root
}

// used only for testing
func SetConf(customConf *config.Config) func() {
	oldConf := serviceConfig
	serviceConfig = customConf

	return func() {
		serviceConfig = oldConf
	}
}
