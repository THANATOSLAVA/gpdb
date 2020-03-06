package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	programNameGpss = "gpss"
	debugHost       = "127.0.0.1"
	// MessageGpssListenAddressPrefix is to record the gpss listen address message for other processes
	MessageGpssListenAddressPrefix = "gpss-listen-address-prefix: "
	// TestFlagGpss is for black box test binary
	TestFlagGpss = "gpss-args"
)

var (
	gpssConfig       string
	debugPort        string
	gpssCmdFlagsInit sync.Once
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
		initGpssLogger() // init logger and handle log rotate
		if debugPort != "" {
			controller.StartDebugServer(debugAddress())
		}
		gplog.Info("using config file: %s", configFile)
		intelligencer, err := services.NewIntelligencer()
		checkErrAndLogExit(err, "fail to new intelligence service")
		config, err := common.GetConfig(configFile)
		checkErrAndLogExit(err, "config file is invalid")
		printConfig(config)
		ctrl, err := controller.NewServerController(config, intelligencer)
		checkErrAndLogExit(err, "fail to new controller")
		ctrl.Run() // starr gpfdist & rpc server
	},
	Version: currentVersion,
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

func getGpssCmdFlags() *pflag.FlagSet {
	initGpssCmdFlags()
	return gpssCmd.PersistentFlags()
}

// TODO build gpss.test for pipeline

func initGpssCmdFlags() {
	gpssCmdFlagsInit.Do(func() {
		gpssCmd.PersistentFlags().StringVar(&debugPort, FlagNameDebugPort.String(), "", "enable pprof debug server at specified port")
	})
	rootCmdFlags := getRootCmdFlags()
	gpssCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
}

func init() {
	initGpssCmdFlags()
}
