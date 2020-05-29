package cmd

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

const (
	programNameGpsscli = "gpsscli"
	defaultGpssHost    = "127.0.0.1"
	defaultGpssPort    = "5000"
)

var (
	gpssHost  string
	gpssPort  string
	noCheckCA bool
	cliConfig string
)

var (
	errLackOfConfigFile   = errors.New("A config file is needed")
	errLackOfJobID        = errors.New("A job ID is needed")
	errAppendClientCA     = errors.New("Could not append client ca")
	errReadGpsscliConfig  = errors.New("Read gpsscli config file failed")
	errParseGpsscliConfig = errors.New("Parse gpsscli config file failed")
)

// gpsscliCmd represents the gpsscli command
var gpsscliCmd = &cobra.Command{
	Use:   "gpsscli",
	Short: "gpsscli is client command utility for the Greenplum Stream Server.",
	Long: `gpsscli provides subcommands to manage Greenplum Stream Server load jobs
and to view job status, progress, and history.`,
	Version: currentVersion,
}

func initGpsscliLogger() {
	initLogger(programNameGpsscli)
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
		os.Exit(1)
	}
}

// ExecuteGpsscliCmd executes the gpsscli command
func ExecuteGpsscliCmd() {
	defer tearDown()
	if err := gpsscliCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// GetGpsscliCmd returns gpsscli command for doc
func GetGpsscliCmd() *cobra.Command {
	return gpsscliCmd
}

func init() {
	rootCmdFlags := getRootCmdFlags()
	gpsscliCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
	gpsscliCmd.PersistentFlags().StringVar(&gpssHost, FlagNameGpssHost.String(), defaultGpssHost, "gpss host address")
	gpsscliCmd.PersistentFlags().StringVar(&gpssPort, FlagNameGpssPort.String(), defaultGpssPort, "gpss host port")
	gpsscliCmd.PersistentFlags().BoolVar(&noCheckCA, FlagNameNoCheckCA.String(), false, "allow connections to gpss server without certs")
	gpsscliCmd.PersistentFlags().StringVar(&cliConfig, FlagNameConfig.String(), "", "gpsscli JSON configuration file")
}

// can we replace this function with the common.GetConfig?
func getConfig(cfgFile string) (*common.Config, error) {
	conf := &common.Config{}
	content, err := ioutil.ReadFile(cfgFile)
	if err != nil {
		return nil, errReadGpsscliConfig
	}
	if err := json.Unmarshal(content, conf); err != nil {
		return nil, errParseGpsscliConfig
	}
	return conf, nil
}

func updateGpssAddress(conf *common.Config) {
	if gpssHost == defaultGpssHost && conf.ListenAddress.Host != "" {
		gplog.Debug("Update gpss host from %s to %s", gpssHost, conf.ListenAddress.Host)
		gpssHost = conf.ListenAddress.Host
	}
	if gpssPort == defaultGpssPort && conf.ListenAddress.Port != 0 {
		gplog.Debug("Update gpss port from %s to %d", gpssPort, conf.ListenAddress.Port)
		gpssPort = fmt.Sprintf("%v", conf.ListenAddress.Port)
	}
}

func getTLSConfig(sslConfig common.SSLConfig) (*tls.Config, error) {
	config := &tls.Config{}
	if sslConfig.CertFile != "" && sslConfig.KeyFile != "" {
		certificate, err := tls.LoadX509KeyPair(sslConfig.CertFile, sslConfig.KeyFile)
		if err != nil {
			return nil, err
		}
		config.Certificates = []tls.Certificate{certificate}
	}
	certPool := x509.NewCertPool()
	ca, err := ioutil.ReadFile(sslConfig.CAFile)
	if err != nil {
		return nil, err
	}
	if ok := certPool.AppendCertsFromPEM(ca); !ok {
		return nil, errAppendClientCA
	}
	config.RootCAs = certPool
	return config, nil
}

// grpcDial design:
// 0. if cli config file is set, Parse it and update gpss address if needed
// 1. if --noCheckCA flag is set, use encrypted grpc connection, but don't check CA
// 2. if there is CAFile in cliConfig, use SSL connection
//    else try insecure connection
// if failed, the program will log and exit with status 2
func grpcDial() *grpc.ClientConn {
	var err error
	defer func() {
		checkErrAndLogExit(err, "grpc dial failed")
	}()
	var conn *grpc.ClientConn
	if cliConfig != "" {
		conf, err1 := getConfig(cliConfig)
		if err1 != nil {
			err = err1
			return nil
		}
		//Override gpssHost and gpssPort if they are default values
		updateGpssAddress(conf)
		sslConfig := conf.ListenAddress.Certificate
		if sslConfig.CAFile != "" && !noCheckCA {
			config, err2 := getTLSConfig(sslConfig)
			if err2 != nil {
				err = err2
				return nil
			}
			creds := credentials.NewTLS(config)
			addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
			gplog.Debug("Encrypted grpc connection to %s", addr)
			conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(creds))
			return conn
		}
	}

	addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
	if noCheckCA {
		gplog.Debug("Encrypted grpc connection to %s, but don't check certificate", addr)
		config := &tls.Config{
			InsecureSkipVerify: true,
		}
		creds := credentials.NewTLS(config)
		conn, err = grpc.Dial(addr, grpc.WithTransportCredentials(creds))
	} else {
		gplog.Debug("Insecure grpc connection to %s", addr)
		conn, err = grpc.Dial(addr, grpc.WithInsecure())
	}
	return conn
}

func newJobIdentifierByName(name string) *jobapi.JobIdentifier {
	return &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobName{JobName: name}}
}

func newJobIdentifierByID(jobID string) *jobapi.JobIdentifier {
	return &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: jobID}}
}

func getJobIdentifier(identifier string, client jobapi.JobServiceClient) *jobapi.JobIdentifier {
	_, ok := listJobByName(identifier, client)
	//the identifier is name
	if ok {
		return newJobIdentifierByName(identifier)
	}
	return newJobIdentifierByID(identifier)
}
