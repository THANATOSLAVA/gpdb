package main

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/pivotal/gp-stream-server/utils/dbgserver"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/spf13/cobra"

	_ "net/http/pprof"
)

var header string
var debugPort int
var logDir string

func gpssLogPrefix(level string) string {
	logTimestamp := operating.System.Now().Format("20060102:15:04:05.000")
	frameCount := 3
	_, file, line, ok := runtime.Caller(frameCount)

	if ok && debugPort > 0 {
		for file[len(file)-8:] == "gplog.go" {
			// Skip this frame if it's still in gplog library.
			// We want the first frame that calls gplog functions.
			frameCount++
			_, file, line, ok = runtime.Caller(frameCount)
		}
		return fmt.Sprintf("%s %s %s:%v: ", logTimestamp, fmt.Sprintf(header, level), file, line)
	}
	return fmt.Sprintf("%s %s", logTimestamp, fmt.Sprintf(header, level))
}

func initializeLogger() {
	header = gplog.GetHeader("gpss")
	gplog.InitializeLogging("gpss", logDir)
	gplog.SetLogPrefixFunc(gpssLogPrefix)
}

func reinitializeLogger() {
	gplog.ReinitializeLogging("gpss", logDir)
	gplog.SetLogPrefixFunc(gpssLogPrefix)
}

func setup() {
	initializeLogger()
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
	}
	errorCode := gplog.GetErrorCode()
	os.Exit(errorCode)
}

func run(cmd *cobra.Command, args []string) {
	defer tearDown()
	setup()

	if debugPort > 0 {
		err := dbgserver.StartDebugServer(debugPort)
		if err != nil {
			gplog.FatalOnError(err, "started debug server failed")
			// if cloud not start debug server in debug mode, init should failed, so panic here
		}
	}

	configFile := ""
	if len(args) > 0 {
		configFile = args[0]
		gplog.Info("using config file: %s", configFile)
	}

	config, err := common.GetConfig(configFile)
	//TODO: may need to test gpss server can not start sucessfully when config is error
	gplog.FatalOnError(err, "Can not start gpss")
	common.GpssConfig = config
	controller.Run(common.GpssConfig)
}

func main() {
	//the current pid file writing mechanism is roughly overwrite..
	dir, _ := os.Getwd()
	pidFile := filepath.Join(dir, "gpss.pid")
	ioutil.WriteFile(pidFile, []byte(fmt.Sprintf("%d", os.Getpid())), 0664)

	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, syscall.SIGUSR2)
	go func() {
		for sig := range sigChannel {
			switch sig {
			case syscall.SIGUSR2:
				rts := operating.System.Now().Format("20060102:15:04:05.000")
				fmt.Printf("gpss log file rotate at %s\r\n", rts)
				reinitializeLogger()
				gplog.Info("Set gpss log file rotate at %s\n", rts)
			default:
			}
		}
	}()

	var rootCmd = &cobra.Command{
		Use:          "gpss",
		Version:      version.VERSION,
		Run:          run,
		SilenceUsage: true,
	}
	rootCmd.PersistentFlags().IntVar(&debugPort, "debug-port", 0, "enable pprof debug server at specified port")
	rootCmd.PersistentFlags().StringVarP(&logDir, "log-dir", "l", "", "gpss log directory")
	rootCmd.Execute()
}
