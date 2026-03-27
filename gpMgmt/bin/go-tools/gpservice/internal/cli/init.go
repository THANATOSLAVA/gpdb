package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/internal/platform"
	svcConfig "github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	platformVar    = platform.GetPlatform()
	agentPort      int
	caCertPath     string
	gpHome         string
	logDir         string
	hubPort        int
	hostnames      []string
	hostfilePath   string
	serverCertPath string
	serverKeyPath  string
	serviceName    string
	noTlsFlag      bool
)

func InitCmd() *cobra.Command {
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize gpservice as a systemd service",
		Args:  cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Lookup("host").Changed && cmd.Flags().Lookup("hostfile").Changed {
				return fmt.Errorf("cannot use --host and --hostfile together")
			}

			if !cmd.Flags().Lookup("no-tls").Changed && !cmd.Flags().Lookup("ca-certificate").Changed &&
				!cmd.Flags().Lookup("server-certificate").Changed && !cmd.Flags().Lookup("server-key").Changed {
				return fmt.Errorf("no security options specified. Use either --no-tls for insecure communication or provide " +
					"the certificates using --ca-certificate, --server-certificate and --server-key for secure communication")
			}

			if cmd.Flags().Lookup("no-tls").Changed && (cmd.Flags().Lookup("ca-certificate").Changed ||
				cmd.Flags().Lookup("server-certificate").Changed || cmd.Flags().Lookup("server-key").Changed) {
				return fmt.Errorf("cannot specify --no-tls and certificates together. Use either --no-tls for insecure communication " +
					"or provide the certificates using --ca-certificate, --server-certificate and --server-key for secure communication")
			}

			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			err := runInitCmd()
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	v := viper.New()
	v.AutomaticEnv()

	initCmd.Flags().IntVar(&agentPort, "agent-port", constants.DefaultAgentPort, `Port on which the agents should listen`)
	initCmd.Flags().StringVar(&gpHome, "gphome", "/usr/local/greenplum-db", `Path to GPDB installation`)
	viper.BindPFlag("gphome", initCmd.Flags().Lookup("gphome")) // nolint
	initCmd.Flags().IntVar(&hubPort, "hub-port", constants.DefaultHubPort, `Port on which the hub should listen`)
	initCmd.Flags().StringVar(&logDir, "log-dir", "", `Path to greenplum log directory`)
	initCmd.Flags().StringVar(&serviceName, "service-name", constants.DefaultServiceName, `Name for the generated systemd service file`)
	initCmd.Flags().StringVar(&caCertPath, "ca-certificate", "", `Path to SSL/TLS CA certificate`)
	initCmd.Flags().StringVar(&serverCertPath, "server-certificate", "", `Path to hub SSL/TLS server certificate`)
	initCmd.Flags().StringVar(&serverKeyPath, "server-key", "", `Path to hub SSL/TLS server private key`)
	initCmd.Flags().StringArrayVar(&hostnames, "host", []string{}, `Segment hostname`)
	initCmd.Flags().StringVar(&hostfilePath, "hostfile", "", `Path to file containing a list of segment hostnames`)
	initCmd.Flags().BoolVar(&noTlsFlag, "no-tls", false, "Set this flag if need to run hub and agents without transport layer security (TLS)")

	initCmd.MarkFlagsOneRequired("host", "hostfile")
	initCmd.MarkFlagsRequiredTogether("ca-certificate", "server-certificate", "server-key")

	gpHome = v.GetString("gphome")

	return initCmd
}

func runInitCmd() error {
	if gpHome == "" {
		return fmt.Errorf("no value found for gphome, please provide a valid gphome using --gphome or set the GPHOME env variable")
	}

	if _, err := os.Stat(gpHome); os.IsNotExist(err) {
		return fmt.Errorf("gphome path %s does not exist", gpHome)
	}

	if agentPort == hubPort {
		return errors.New("hub port and agent port must be different")
	}

	// Convert file/directory paths to absolute path before writing to service configuration file
	err := resolveAbsolutePaths()
	if err != nil {
		return err
	}

	hostnames, err := getHostnames()
	if err != nil {
		return err
	}

	err = InitGpService(hubPort, agentPort, hostnames, logDir, serviceName,
		gpHome, caCertPath, serverCertPath, serverKeyPath, noTlsFlag, false)
	if err != nil {
		return err
	}

	gplog.Info("Run 'gpservice start' to start the services")
	return nil
}

func InitGpService(hubPort, agentPort int, hostnames []string, logDir, serviceName,
	gpHome, caCertPath, serverCertPath, serverKeyPath string, noTlsFlag, defaultConfig bool) error {

	credentials := &utils.GpCredentials{}

	if !noTlsFlag {
		credentials = &utils.GpCredentials{
			CACertPath:     caCertPath,
			ServerCertPath: serverCertPath,
			ServerKeyPath:  serverKeyPath,
			TlsEnabled:     true,
		}
		if _, err := utils.System.Stat(caCertPath); errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("missing ca-certificate file %s. Make sure the file exists and is accessible", caCertPath)
		}
		if _, err := utils.System.Stat(serverCertPath); errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("missing server-certificate file %s. Make sure the file exists and is accessible", serverCertPath)
		}
		if _, err := utils.System.Stat(serverKeyPath); errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("missing server-key file %s. Make sure the file exists and is accessible", serverKeyPath)
		}
	} else {
		credentials.TlsEnabled = false
	}

	err := svcConfig.Create(hubPort, agentPort, hostnames, logDir, serviceName, gpHome, credentials, false)
	if err != nil {
		return err
	}

	err = platformVar.CreateServiceDir(hostnames)
	if err != nil {
		return err
	}

	err = platformVar.CreateAndInstallHubServiceFile(gpHome, serviceName)
	if err != nil {
		return err
	}

	err = platformVar.CreateAndInstallAgentServiceFile(hostnames, gpHome, serviceName)
	if err != nil {
		return err
	}

	err = platformVar.EnableUserLingering(hostnames)
	if err != nil {
		return err
	}

	svcConfig.CheckOpenFilesLimitOnHosts(hostnames)

	return err
}

func resolveAbsolutePaths() error {
	paths := []*string{&caCertPath, &serverCertPath, &serverKeyPath, &logDir, &gpHome}
	for _, path := range paths {
		p, err := filepath.Abs(*path)
		if err != nil {
			return fmt.Errorf("failed to resolve absolute path for %s: %w", *path, err)
		}
		*path = p
	}

	return nil
}

func getHostnames() ([]string, error) {
	var result []string

	if len(hostnames) == 0 {
		contents, err := utils.System.ReadFile(hostfilePath)
		if err != nil {
			return []string{}, fmt.Errorf("failed to read hostfile %s: %w", hostfilePath, err)
		}

		hostnames = strings.Fields(string(contents))
	}

	for _, host := range hostnames {
		if host != "" {
			result = append(result, host)
		}
	}

	if len(result) < 1 {
		return []string{}, fmt.Errorf("no host name found, please provide a valid input host name using either --host or --hostfile")
	}

	return result, nil
}

func SetPlatform(p platform.Platform) {
	platformVar = p
}

func ResetPlatform() {
	platformVar = platform.GetPlatform()
}
