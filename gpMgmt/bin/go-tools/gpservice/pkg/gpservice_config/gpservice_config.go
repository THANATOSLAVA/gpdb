package gpservice_config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
	"google.golang.org/grpc"
)

var (
	ConnectToHub       = connectToHubFunc
	IsGPServiceRunning = IsGPServiceRunningFunc
)

type Config struct {
	HubPort       int      `json:"hubPort"`
	AgentPort     int      `json:"agentPort"`
	Hostnames     []string `json:"hostnames"`
	LogDir        string   `json:"logDir"`
	ServiceName   string   `json:"serviceName"`
	GpHome        string   `json:"gphome"`
	DefaultConfig bool     `json:"defaultConfig"`
	GPDBBaseDir   string   `json:"gpdbBaseDir"`

	Credentials utils.Credentials
}

func (conf *Config) Write() error {
	err := conf.SetupGreenplumBaseDir()
	if err != nil {
		return err
	}

	filepath, err := getConfigFilePath()
	if err != nil {
		return fmt.Errorf("creating service configuration file: %w", err)
	}

	file, err := utils.System.OpenFile(filepath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("could not create service config file %s: %w", filepath, err)
	}
	defer file.Close()

	contents, err := json.MarshalIndent(conf, "", "")
	if err != nil {
		return fmt.Errorf("could not create service config file %s: %w", filepath, err)
	}

	_, err = file.Write(contents)
	if err != nil {
		return fmt.Errorf("could not write to service config file %s: %w", filepath, err)
	}

	err = conf.copyConfigFileToAgents(filepath)
	if err != nil {
		return err
	}

	return nil
}

func (conf *Config) Remove() error {
	filepath, err := getConfigFilePath()
	if err != nil {
		return fmt.Errorf("deleting service configuration file: %w", err)
	}

	_, err = remote.ExecuteRemoteCmd(conf.Hostnames, fmt.Sprintf("rm %s", filepath))
	if err != nil {
		return fmt.Errorf("failed to delete service configuration file %s: %w", filepath, err)
	}

	gplog.Verbose("Successfully deleted service configuration file %s", filepath)
	return nil
}

func Create(hubPort, agentPort int, hostnames []string, logdir, serviceName, gphome,
	gpdbBaseDir string, creds utils.Credentials, defaultConfig bool) error {
	conf := &Config{
		HubPort:       hubPort,
		AgentPort:     agentPort,
		Hostnames:     hostnames,
		LogDir:        logdir,
		ServiceName:   serviceName,
		GpHome:        gphome,
		GPDBBaseDir:   gpdbBaseDir,
		Credentials:   creds,
		DefaultConfig: defaultConfig,
	}

	return conf.Write()
}

func Read() (*Config, error) {
	config := &Config{}
	config.Credentials = &utils.GpCredentials{}

	filepath, err := getConfigFilePath()
	if err != nil {
		return nil, fmt.Errorf("reading service configuration file: %w", err)
	}

	contents, err := utils.System.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("could not open service config file %s: %w", filepath, err)
	}

	err = json.Unmarshal(contents, &config)
	if err != nil {
		return nil, fmt.Errorf("could not parse service config file %s: %w", filepath, err)
	}

	return config, nil
}

func (conf *Config) copyConfigFileToAgents(filepath string) error {
	err := remote.ExecuteRemoteCopy(conf.Hostnames, filepath, filepath)
	if err != nil {
		return fmt.Errorf("could not copy %s to segment hosts: %w", filepath, err)
	}

	return nil
}

func (conf *Config) SetupGreenplumBaseDir() error {
	errPrefix := "initialising GPDB base directory"

	err := os.MkdirAll(conf.GetGPDBUtilsDir(), 0755)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	gpConfigDir := filepath.Dir(utils.GetServiceTaskConfigPath())
	err = os.MkdirAll(gpConfigDir, 0755)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	return nil
}

func (conf *Config) GetGPDBUtilsDir() string {
	return filepath.Join(conf.GPDBBaseDir, constants.GPDBUtilsDirName)
}

func (conf *Config) GetGPDBLogDir() string {
	return conf.LogDir
}

func connectToHubFunc(conf *Config) (idl.HubClient, error) {
	errPrefix := fmt.Sprintf("could not connect to hub on port %d", conf.HubPort)
	var opts []grpc.DialOption
	credentials, err := conf.Credentials.LoadClientCredentials()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	opts = append(opts, grpc.WithTransportCredentials(credentials))

	address := net.JoinHostPort("localhost", strconv.Itoa(conf.HubPort))
	conn, err := grpc.NewClient(address, opts...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	return idl.NewHubClient(conn), nil
}

func getConfigFilePath() (string, error) {
	gpBaseDir, err := greenplum.GetBaseDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(gpBaseDir, constants.ConfigFileName), nil
}

func IsGPServiceRunningFunc(Conf *Config) bool {
	_, err := ConnectToHub(Conf)
	if err != nil {
		return false
	} else {
		//#ENABLE_AGENTS: This code will not be executed on 6x,
		//but needs to be enabled when agents/tls mode are enabled
		//else {
		//	_, err = client.ReportAgentHealth(context.Background(), &idl.ReportAgentHealthRequest{})
		//	if err != nil {
		//		return false
		//	}
		//}
		var opts []grpc.DialOption
		credentials, err := Conf.Credentials.LoadClientCredentials()
		if err != nil {
			return false
		}

		opts = append(opts, grpc.WithTransportCredentials(credentials))

		address := net.JoinHostPort("localhost", strconv.Itoa(Conf.HubPort))
		conn, err := grpc.NewClient(address, opts...)
		if err != nil {
			return false
		}
		healthErr := utils.CheckGRPCServerHealth(conn)
		if healthErr != nil {
			return false
		}
	}
	return true
}

/*
CheckGpServiceIsConfigured check if gpservice.conf file exists on the ConfigFilePath
if file exists validate that it has some content
return true if file exists and has some content else false
*/
func CheckGpServiceIsConfigured() bool {
	filepath, _ := getConfigFilePath()
	fileInfo, err := os.Stat(filepath)
	if os.IsNotExist(err) {
		return false
	} else if err != nil {
		return false
	}

	// Check if the file is not empty
	if fileInfo.Size() == 0 {
		os.Remove(filepath)
		return false
	}
	return true
}

func SetConnectToHub(hubClient *mock_idl.MockHubClient) {
	ConnectToHub = func(conf *Config) (idl.HubClient, error) {
		return hubClient, nil
	}
}

func ResetConnectToHub() {
	ConnectToHub = connectToHubFunc
}
