package cli

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blang/semver"
	"google.golang.org/grpc/credentials/insecure"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/cmd/common"
	cmdcommon "github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/services"
	dataapiutil "github.com/pivotal/gp-stream-server/utils/dataapi"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

const (
	defaultGpssHost = "127.0.0.1"
	defaultGpssPort = "5000"
)

// VersionMessage
const (
	CliVersionMessage       = "Client version is "
	ServerVersionMessageNA  = "Server Version is NA"
	_envDisableVersionCheck = "GPSS_DISABLE_VERSION_CHECK"
)

var (
	gpssHost    string
	gpssPort    string
	noCheckCA   bool
	cliConfig   string
	versionFlag bool
	cliUserName string
	cliPassword string
)

var (
	errLackOfConfigFile                 = errors.New("A config file is needed")
	errLackOfJobID                      = errors.New("A job ID is needed")
	errReadGpsscliConfig                = errors.New("Read gpsscli config file failed")
	errParseGpsscliConfig               = errors.New("Parse gpsscli config file failed")
	errSetJobNameWithMultipleJobConfigs = errors.New("Can not set job name when submit multiple jobs")
)

// gpsscliCmd represents the gpsscli command
var gpsscliCmd = &cobra.Command{
	Use:   "gpsscli",
	Short: "gpsscli is client command utility for the Greenplum Stream Server.",
	Long: `gpsscli provides subcommands to manage Greenplum Stream Server load jobs
and to view job status, progress, and history.`,
	Run: func(cmd *cobra.Command, args []string) {
		if versionFlag {
			printVersion(context.Background())
		} else {
			_ = cmd.Help()
		}
	},
}

func printVersion(ctx context.Context) {
	initDefaultGpsscliLogger()
	conn := grpcDial()
	fmt.Printf(CliVersionMessage+"%v\n", version.Version)
	if version := getServerVersion(ctx, conn); version != "" {
		fmt.Printf("Server version is %v\n", version)
	}
}

func getServerVersion(ctx context.Context, conn *grpc.ClientConn) string {
	var (
		req    = &api.VersionRequest{}
		res    *api.VersionResponse
		client = api.NewManagementServiceClient(conn)
		err    error
	)
	if res, err = client.Version(ctx, req); err != nil {
		fmt.Println(ServerVersionMessageNA)
		gpss.Glogger.Debugf("failed to request server version, err: %v", err)
		return ""
	}
	return res.Version
}

// checkClientAndServerVersions will check gpsscli version and gpss version,
// if the major versions are different or minor versions are different,
// it will output a version mismatch log.
// If env GPSS_DISABLE_VERSION_CHECK is set to true, the check will be skipped
func checkClientAndServerVersions(ctx context.Context, conn *grpc.ClientConn) {
	var (
		s                   = os.Getenv(_envDisableVersionCheck)
		disableVersionCheck bool
	)
	if disableVersionCheck, _ = strconv.ParseBool(s); disableVersionCheck {
		return
	}
	var (
		clientVersionString = version.Version
		clientVersion       semver.Version
		serverVersionString = getServerVersion(ctx, conn)
		serverVersion       semver.Version
		err                 error
	)
	// if versions are same, return success directly and don't check if they are valid numbers,
	// because if the versions are all "None", it is legal too.
	if clientVersionString == serverVersionString {
		return
	}
	if clientVersion, err = semver.Make(clientVersionString); err != nil {
		fmt.Printf("error parse client version: %s, err: %v\n", clientVersionString, err)
		return
	}
	if serverVersion, err = semver.Make(serverVersionString); err != nil {
		fmt.Printf("error parse server version: %s, err: %v\n", serverVersionString, err)
		return
	}
	if clientVersion.Major != serverVersion.Major || clientVersion.Minor != serverVersion.Minor {
		fmt.Printf("[WARN] gpsscli version: %s and gpss version: %s mismatch\n", clientVersionString, serverVersionString)
	}
}

func initDefaultGpsscliLogger() {
	initGpsscliLogger("", "")
}

// log level: use each argument if is set, or use default value
func initGpsscliLogger(backendLevel, frontendLevel string) {
	b, f := getGpsscliLogLevel()
	if "" == backendLevel {
		backendLevel = b
	}
	if "" == frontendLevel {
		frontendLevel = f
	}
	logOption := &services.LoggerOption{
		ProgramName:            gpss.ProgramNameGpsscli,
		Dir:                    common.LogDir,
		BackendLevel:           backendLevel,
		FrontendLevel:          frontendLevel,
		EnableFrontendCSVLog:   common.CSVLog,
		EnableFrontendLogColor: common.EnableLogColor,
		DatetimeSuffixFormat:   gpss.DateFormat,
	}
	gpsscliLogger, err := services.NewLogger(logOption)
	common.CheckErrAndLogExit(err, "initGpsscliLogger failed")
	gpss.InitGlobalLogger(gpsscliLogger)
}

// will exit program if parse config failed
func getGpsscliLogLevel() (backendLevel, frontendLevel string) {
	if "" != cliConfig {
		conf, err := getConfig(cliConfig)
		common.CheckErrAndLogExit(err, "initGpsscliLogger parse config failed")
		backendLevel = conf.GetBackendLogLevel()
		frontendLevel = conf.GetFrontendLogLevel()
	}
	if "" == backendLevel {
		backendLevel = gpss.LogLevelDebug
	}
	if "" == frontendLevel {
		frontendLevel = gpss.LogLevelInfo
	}
	return
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
		os.Exit(common.InternalError)
	}
}

// ExecuteGpsscliCmd executes the gpsscli command
func ExecuteGpsscliCmd() {
	defer tearDown()
	if err := gpsscliCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(common.InternalError)
	}
}

// GetGpsscliCmd returns gpsscli command for doc
func GetGpsscliCmd() *cobra.Command {
	return gpsscliCmd
}

func init() {
	rootCmdFlags := common.GetRootCmdFlags()
	gpsscliCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
	gpsscliCmd.PersistentFlags().StringVar(&gpssHost, common.FlagNameGpssHost.String(), defaultGpssHost, "gpss host address")
	gpsscliCmd.PersistentFlags().StringVar(&gpssPort, common.FlagNameGpssPort.String(), defaultGpssPort, "gpss host port")
	gpsscliCmd.PersistentFlags().BoolVar(&noCheckCA, common.FlagNameNoCheckCA.String(), false, "allow connections to gpss server without certs")
	gpsscliCmd.PersistentFlags().StringVar(&cliConfig, common.FlagNameConfig.String(), "", "gpsscli JSON configuration file")
	gpsscliCmd.PersistentFlags().BoolVarP(&versionFlag, common.FlagNameVersion.String(), "v", false, "show version information")
	gpsscliCmd.PersistentFlags().StringVarP(&cliUserName, common.FlagNameUserName.String(), "U", "", "gpsscli username for authentication check")
	gpsscliCmd.PersistentFlags().StringVarP(&cliPassword, common.FlagNamePassword.String(), "P", "", "gpsscli password for authentication check")
}

// can we replace this function with the common.GetConfig?
func getConfig(cfgFile string) (*cmdcommon.Config, error) {
	conf := &cmdcommon.Config{}
	content, err := os.ReadFile(cfgFile)
	if err != nil {
		return nil, errReadGpsscliConfig
	}
	if err := json.Unmarshal(content, conf); err != nil {
		return nil, errParseGpsscliConfig
	}
	return conf, nil
}

func updateGpssAddress(conf *cmdcommon.Config) {
	if gpssHost == defaultGpssHost && conf.ListenAddress.Host != "" {
		gpss.Glogger.Debugf("Update gpss host from %s to %s", gpssHost, conf.ListenAddress.Host)
		gpssHost = conf.ListenAddress.Host
	}
	if gpssPort == defaultGpssPort && conf.ListenAddress.Port != 0 {
		gpss.Glogger.Debugf("Update gpss port from %s to %d", gpssPort, conf.ListenAddress.Port)
		gpssPort = fmt.Sprintf("%v", conf.ListenAddress.Port)
	}
}

// grpcDial design:
//  0. if cli config file is set, Parse it and update gpss address if needed
//  1. if --noCheckCA flag is set, use encrypted grpc connection, but don't check CA
//  2. if there is CAFile in cliConfig, use SSL connection
//     else try insecure connection
//
// if failed, the program will log and exit with status 2
func grpcDial() *grpc.ClientConn {
	var (
		conn *grpc.ClientConn
		err  error
	)
	defer func() {
		common.CheckErrAndLogExit(err, "grpc dial failed")
		checkClientAndServerVersions(context.Background(), conn)
	}()
	// GRPC Authentication
	auth := &dataapiutil.Authentication{
		Username: cliUserName,
		Password: cliPassword,
	}
	if cliConfig != "" {
		conf, err1 := getConfig(cliConfig)
		if err1 != nil {
			err = err1
			return nil
		}
		//Override gpssHost and gpssPort if they are default values
		updateGpssAddress(conf)
		sslConfig := conf.ListenAddress.Certificate
		if sslConfig != nil && sslConfig.CAFile != "" && !noCheckCA {
			config := sslConfig.GetTLSConfig()
			creds := credentials.NewTLS(config)
			addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
			gpss.Glogger.Debugf("Encrypted grpc connection to %s", addr)
			if auth.Username != "" && auth.Password != "" {
				conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(creds), grpc.WithPerRPCCredentials(auth))
			} else {
				conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(creds))
			}
			return conn
		}
	}

	addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
	if noCheckCA {
		gpss.Glogger.Debugf("Encrypted grpc connection to %s, but don't check certificate", addr)
		config := &tls.Config{
			InsecureSkipVerify: true,
		}
		creds := credentials.NewTLS(config)
		if auth.Username != "" && auth.Password != "" {
			conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(creds), grpc.WithPerRPCCredentials(auth))
		} else {
			conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(creds))
		}
	} else {
		if auth.Username != "" && auth.Password != "" {
			conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithPerRPCCredentials(auth))
		} else {
			conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		}
	}
	return conn
}

func NewJobIdentifierByName(name string) *api.JobIdentifier {
	return &api.JobIdentifier{Unit: &api.JobIdentifier_JobName{JobName: name}}
}

func newJobIdentifierByID(jobID string) *api.JobIdentifier {
	return &api.JobIdentifier{Unit: &api.JobIdentifier_JobId{JobId: jobID}}
}

func DetermineJobName(inputJobConfigFile string, inputJobName string) string {
	if inputJobName != "" {
		return inputJobName
	}

	jobConfigFileName := filepath.Base(inputJobConfigFile)
	return strings.TrimSuffix(jobConfigFileName, filepath.Ext(jobConfigFileName))
}

func checkRPCError(err error, msg string) {
	if s, ok := status.FromError(err); ok {
		gpss.Glogger.Infof(msg+", code: %v, message: %v", s.Code(), s.Message())
		os.Exit(common.RpcError)
	} else {
		common.CheckErrAndLogExit(err, msg)
	}
}

// RemoveJobResponse,StopJobResponse, both impliment the
// jobResponses interface, and are needed to be printed
// by printResp

type jobResponses interface {
	GetSuccessJobs() []*api.JobResponse
	GetFailedJobs() []*api.JobResponse
}

func printResp(resp jobResponses) {
	if resp == nil {
		fmt.Println("Response message is nil.")
		return
	}
	format := "%-36s%-36s%-8s%s\n"
	header := fmt.Sprintf(format, "JobName", "JobID", "Result", "Reason")
	fmt.Print(header)
	successJobs := resp.GetSuccessJobs()
	failedJobs := resp.GetFailedJobs()
	for _, jobResp := range successJobs {
		fmt.Printf(format, jobResp.GetJobName(), jobResp.GetJobId(), "success", "")
	}
	for _, jobResp := range failedJobs {
		fmt.Printf(format, jobResp.JobName, jobResp.JobId, "failed", jobResp.FailedReason)
	}
}
