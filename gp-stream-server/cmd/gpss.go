package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	debugHost = "127.0.0.1"
	// MessageGpssListenAddressPrefix is to record the gpss listen address message for other processes
	MessageGpssListenAddressPrefix = "gpss-listen-address-prefix: "
	// TestFlagGpss is for black box test binary
	TestFlagGpss = "gpss-args"
)

var (
	gpssConfig       string
	debugPort        string
	clearJobStore    bool
	daemon           bool
	gpssCmdFlagsInit sync.Once
)

// e2e test stuff
var (
	e2eFlag  bool                // is e2e test
	GpssStop = make(chan func()) // GpssStop stops gpss server gracefully
)

// gpssCmd represents the gpss command
var gpssCmd = &cobra.Command{
	Use:   "gpss",
	Short: "gpss command starts a greenplum stream server",
	Long: `gpss command starts a greenplum stream server that 
include a gpfdist sever and a rpc server`,
	Run: func(cmd *cobra.Command, args []string) {
		if daemon {
			var (
				args []string
				exe  string
				err  error
			)
			for _, arg := range os.Args {
				if arg == "-d" || arg == "--daemon" {
					continue
				}
				args = append(args, arg)
			}
			if exe, err = os.Executable(); err != nil {
				fmt.Printf("error get executable, err:%v\n", err)
				return
			}
			if _, err = os.StartProcess(exe, args, &os.ProcAttr{}); err != nil {
				fmt.Printf("error start daemon process, err:%v\n", err)
				return
			}
			return
		}

		var configFile string

		if "" != gpssConfig {
			configFile = gpssConfig
		} else {
			if len(args) > 0 {
				configFile = args[0]
			}
		}

		// parse config file
		config, err := common.GetConfig(configFile)
		checkErrAndLogExit(err, "config file is invalid")
		config.SetLoggingDir(logDir) // set here, used for gpss server progress log later

		// init logger
		var frontendLogLevel string
		if verbose {
			frontendLogLevel = gpss.LogLevelDebug
		} else {
			frontendLogLevel = config.GetFrontendLogLevel()
		}
		initGpssLogger(config.GetBackendLogLevel(), frontendLogLevel, config.GetRotatePolicy())
		if len(args) > 0 && gpssConfig == "" {
			gpss.Glogger.Warning("this command line format would be deprecated soon. please use 'gpss -c gpss.json' instead")
		}
		printConfigFile(configFile) // print config file

		// debug port
		if debugPort != "" {
			runtime.SetBlockProfileRate(1)
			controller.StartDebugServer(debugAddress())
		} else if config.ListenAddress.DebugPort > 0 {
			host := debugHost
			if config.GetListenHost() != "" {
				host = config.GetListenHost()
			}
			localDebugAddress := fmt.Sprintf("%s:%d", host, config.GetDebugPort())
			runtime.SetBlockProfileRate(1)
			runtime.SetMutexProfileFraction(1)
			controller.StartDebugServer(localDebugAddress)
		}

		// new intelligence service
		intelligencer, err := services.NewIntelligencer()
		checkErrAndLogExit(err, "fail to new intelligence service")
		// start server
		printConfig(config) //TODO print here?

		// Init job store
		var jobStore gpss.JobStoreService
		if config.Cluster == nil {
			if jfsConf := config.GetJobFileStoreConfig(); jfsConf != nil {
				fileStore, err := services.NewJobFileStore(jfsConf.Directory, gpss.Glogger)
				checkErrAndLogExit(err, "fail to initialize job store")
				defer func() {
					if closeErr := fileStore.Close(); closeErr != nil {
						gpss.Glogger.Errorf("failed to close JobStore. %v", closeErr)
					}
				}()
				jobStore = fileStore
			} else {
				gpss.Glogger.Info("Please set 'JobStore' in the config if you want to save job status.")
				clearJobStore = false
				jobStore = services.NewPseudoJobStore()
			}
		} else {
			// cluster mode is enabled, jobs are stored in etcd forcibly, we will ignore JobStore config and print a warning log
			if config.GetJobFileStoreConfig() != nil {
				gpss.Glogger.Warn("cluster mode is enabled, JobStore config will be ignored...")
			}
			clearJobStore = false
			jobStore = services.NewPseudoJobStore()
		}

		// init prom server
		var jcs gpss.JobCollectService
		if pAddr := config.GetPromAddress(); "" != pAddr {
			// init jc and start prome server
			jc, _ := services.NewJobCollector(&services.JobCollectorOptions{Logger: gpss.Glogger})
			jcs = jc
			opts := &controller.PromOptions{Address: pAddr, Collector: jc}
			err = controller.RunPrometheusServer(opts)
			checkErrAndLogExit(err, "fail to run prometheus controller")
		} else {
			jcs = services.NewPseudoJobCollector()
		}

		opts := &controller.Options{
			Conf:          config,
			Intelligencer: intelligencer,
			ClearJobStore: clearJobStore,
			Collector:     jcs,
			JobStore:      jobStore,
		}

		ctrl, err := controller.NewServerController(opts)
		checkErrAndLogExit(err, "fail to new controller")
		ctrl.Prepare() // prepare server
		if e2eFlag {
			go func() {
				GpssStop <- ctrl.Stop
			}()
		}
		ctrl.Serve() // start rpc server
	},
	Version: currentVersion,
}

func printConfigFile(configFile string) {
	if "" != configFile {
		gpss.Glogger.Infof("using config file: %s", configFile)
	} else {
		gpss.Glogger.Info("using gpss default config")
	}
}

func printConfig(config *common.Config) {
	b, err := json.Marshal(config)
	if nil != err {
		gpss.Glogger.Errorf("marshal config failed: %v", err)
		return
	}
	gpss.Glogger.Infof("config file content:\n%s", b)
	gpss.Glogger.Infof(MessageGpssListenAddressPrefix+"%v", config.GrpcAddress())
}

// ExecuteGpssCmd executes the gpss command
func ExecuteGpssCmd(ise2e bool) {
	e2eFlag = ise2e
	if err := gpssCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(internalError)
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

func initGpssCmdFlags() {
	gpssCmdFlagsInit.Do(func() {
		gpssCmd.PersistentFlags().StringVar(&debugPort, FlagNameDebugPort.String(), "", "enable pprof debug server at specified port")
		gpssCmd.PersistentFlags().BoolVar(&clearJobStore, FlagNameClearJobStore.String(), false, "clear JobStore before gpss starts")
		gpssCmd.PersistentFlags().StringVarP(&gpssConfig, FlagNameConfig.String(), "c", "", "gpss json configuration file. it's preferred to be set.")
		gpssCmd.PersistentFlags().BoolVarP(&daemon, FlagNameDaemon.String(), "d", false, "run gpss as a daemon")
	})
	rootCmdFlags := getRootCmdFlags()
	gpssCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
}

func initGpssLogger(backendLevel, frontendLevel, rotatePolicy string) {
	if "" == backendLevel {
		backendLevel = gpss.LogLevelDebug
	}
	if "" == frontendLevel {
		frontendLevel = gpss.LogLevelInfo
	}
	logOption := &services.LoggerOption{
		ProgramName:            gpss.ProgramNameGpss,
		Dir:                    logDir,
		BackendLevel:           backendLevel,
		FrontendLevel:          frontendLevel,
		EnableFrontendCSVLog:   csvLog,
		EnableFrontendLogColor: enableLogColor,
		RotatePolicy:           rotatePolicy,
		IncludeFields:          true,
		Header:                 services.LogHeaderWithJobId,
	}
	gpssLogger, err := services.NewLogger(logOption)
	checkErrAndLogExit(err, "initGpssLogger failed")
	gpss.InitGlobalLogger(gpssLogger)
}

func init() {
	initGpssCmdFlags()
}
