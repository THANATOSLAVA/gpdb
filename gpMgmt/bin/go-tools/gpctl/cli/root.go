package cli

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	verbose             bool
	quiet               bool
	IsConfigured        bool
	IsGpserviceRunning  bool
	Conf                *gpservice_config.Config
	MasterDataDirectory string
	cmdGpHome           string
)

func RootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:  "gpctl",
		Long: "gpctl is a utility to manage a Greenplum Database System",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) (err error) {
			if quiet && verbose {
				return fmt.Errorf("cannot use --quiet and --verbose together; choose one (use --quiet for minimal output or --verbose for detailed output)")
			}
			// Populate master data directory from environment variable if flag not provided.
			if MasterDataDirectory == "" {
				MasterDataDirectory = os.Getenv("MASTER_DATA_DIRECTORY")
			}

			IsConfigured = gpservice_config.CheckGpServiceIsConfigured()
			if !IsConfigured {
				gpLogdir, _ := greenplum.GetDefaultLogDir()
				utils.InitializeLogger(cmd, gpLogdir, verbose)
				logfile := gplog.GetLogFilePath()
				gplog.Info("Logs can be found at: %s", logfile)

				// fixme if service configured now, can avoid service checks and proceed with starting service
				IsGpserviceRunning = false
				gplog.Verbose("gpservice is not configured")

				return nil
			}

			// Commands that create new clusters (like 'init') or display help don't need a coordinator directory.
			cmdPath := cmd.CommandPath()
			skipCoordCheckCommands := []string{"gpctl init", "gpctl help"}
			needsCoordDir := true
			for _, skipCmd := range skipCoordCheckCommands {
				if cmdPath == skipCmd {
					needsCoordDir = false
					break
				}
			}

			if needsCoordDir && MasterDataDirectory == "" {
				return fmt.Errorf("master data directory not specified. Please specify using '--master-data-directory' flag or set 'MASTER_DATA_DIRECTORY' environment variable")
			}

			if !cmd.Flag("gphome").Changed {
				cmdGpHome = os.Getenv("GPHOME")
				if cmdGpHome == "" {
					gplog.Error("GPHOME is not set. Either run command again with --gphome <value> or set environment variable GPHOME")
					return fmt.Errorf("GPHOME is not set")
				}
			}

			Conf, err = gpservice_config.Read()
			if err != nil {
				return err
			}
			IsGpserviceRunning = gpservice_config.IsGPServiceRunning(Conf)
			utils.InitializeLogger(cmd, Conf.LogDir, verbose)
			if quiet {
				gplog.SetVerbosity(gplog.LOGERROR)
			}
			gplog.Verbose("gpservice is already initialized")

			return
		}}

	root.PersistentFlags().BoolVar(&verbose, "verbose", false, `Provide verbose output`)
	root.PersistentFlags().BoolVar(&quiet, "quiet", false, `Print only errors`)
	root.PersistentFlags().StringVar(&MasterDataDirectory, "master-data-directory", "", `Master data directory`)
	root.PersistentFlags().StringVar(&cmdGpHome, "gphome", "", `Greenplum database installation path (GPHOME). Alternately set environment variable GPHOME`)

	root.CompletionOptions.DisableDefaultCmd = true

	root.AddCommand(
		deleteCmd(),
	)

	return root
}
