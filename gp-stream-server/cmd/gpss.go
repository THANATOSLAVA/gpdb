package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/spf13/cobra"
)

const (
	programNameGpss = "gpss"
	defaultGpssPort = 5000 // default gpss server port for gpkafka.
	debugHost       = "127.0.0.1"
	// MessageGpssListenAddressPrefix is to record the gpss listen address message for other processes
	MessageGpssListenAddressPrefix = "gpss-listen-address-prefix: "
	// TestFlagGpss is for black box test binary
	TestFlagGpss = "gpss-args"
)

var (
	debugPort string
	gpssHost  string
	gpssPort  string
)

// gpssCmd represents the gpss command
var gpssCmd = &cobra.Command{
	Use:   "gpss <config file>",
	Short: "gpss command starts a greenplum stream server",
	Long: `gpss command starts a greenplum stream server that 
include a gpfdist sever and a rpc server`,
	Run: func(cmd *cobra.Command, args []string) {
		var configFile string
		if len(args) > 0 {
			configFile = args[0]
		}
		var debug bool
		if debug = debugPort != ""; debug {
			controller.StartDebugServer(debugAddress())
		}
		initGpssLogger() // init logger and handle log rotate
		gplog.Info("using config file: %s", configFile)
		config, err := common.GetConfig(configFile)
		gplog.FatalOnError(err, "config file is invalid")
		printConfig(config)
		controller.Run(config) // starr gpfdist & rpc server
	},
	Version: currentVersion,
	//SilenceUsage: true,
}

func printConfig(config *common.Config) {
	b, err := json.Marshal(config)
	if nil != err {
		gplog.Info("Marshal config failed: %v", err)
		return
	}
	var buf bytes.Buffer
	err = json.Indent(&buf, b, "", "\t")
	if nil != err {
		gplog.Info("Unmarshal config failed: %v", err)
		return
	}
	gplog.Info("config file content: %s\n", buf.String())
	printListenAddress(config)
}

func printListenAddress(config *common.Config) {
	gplog.Info(MessageGpssListenAddressPrefix+"%v", config.GrpcAddress())
}

func initGpssLogger() {
	initLogger(programNameGpss)
}

// ExecuteGpssCmd executes the gpss command
func ExecuteGpssCmd() {
	if err := gpssCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// GetGpssCmd returns gpss command for doc
func GetGpssCmd() *cobra.Command {
	return gpssCmd
}

func debugAddress() string {
	return debugHost + ":" + debugPort
}

// TODO build gpss.test for pipeline

func init() {
	gpssCmd.PersistentFlags().StringVar(&debugPort, FlagNameDebugPort.String(), "", "enable pprof debug server at specified port")
	gpssCmd.PersistentFlags().StringVar(&gpssHost, FlagNameGpssHost.String(), "127.0.0.1", "gpss host address")
	gpssCmd.PersistentFlags().StringVar(&gpssPort, FlagNameGpssPort.String(), "5000", "gpss host port")
	rootCmdFlags := getRootCmdFlags()
	gpssCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
}
