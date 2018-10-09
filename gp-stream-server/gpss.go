// +build gpss

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/pivotal/gp-stream-server/server"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/pivotal/gp-stream-server/utils/dbgserver"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/spf13/cobra"

	_ "net/http/pprof"
)

var header string
var debugPort int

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
	} else {
		return fmt.Sprintf("%s %s", logTimestamp, fmt.Sprintf(header, level))
	}
}

func initializeLogger() {
	header = gplog.GetHeader("gpss")
	gplog.InitializeLogging("gpss", "")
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
		dbgserver.StartDebugServer(debugPort)
	}

	configFile := ""
	if len(args) > 0 {
		configFile = args[0]
		gplog.Info("using config file: %s", configFile)
	}

	conf := server.GetConfig(configFile)
	controller.GpfdistAddress = conf.GpfdistAddress()
	controller.GpfdistEncrypted = conf.UseSSL()

	if controller.GpfdistEncrypted {
		server := gpfdist.GpfdistServer{
			Flows:               controller.GlobalSessionManager,
			Prefix:              controller.GpssPrefix,
			ListenAddress:       controller.GpfdistAddress,
			CertFile:            conf.Gpfdist.Encryption.CertFile,
			KeyFile:             conf.Gpfdist.Encryption.KeyFile,
			CaFile:              conf.Gpfdist.Encryption.CAFile,
			GetHeaderFunc:       ProtobufHeader,
			GetHeaderLengthFunc: ProtobufHeaderLength,
		}
		server.StartTLS()
	} else {
		server := gpfdist.GpfdistServer{
			Flows:               controller.GlobalSessionManager,
			Prefix:              controller.GpssPrefix,
			ListenAddress:       controller.GpfdistAddress,
			GetHeaderFunc:       ProtobufHeader,
			GetHeaderLengthFunc: ProtobufHeaderLength,
		}
		server.Start()
	}

	controller.Run(conf)
}

func main() {
	var rootCmd = &cobra.Command{
		Use:          "gpss",
		Version:      VERSION,
		Run:          run,
		SilenceUsage: true,
	}
	rootCmd.PersistentFlags().IntVar(&debugPort, "debug-port", 0, "enable pprof debug server at specified port")
	rootCmd.Execute()
}

func ProtobufHeaderLength() int {
	return 8
}

func ProtobufHeader(data []byte, header []byte) {
	var customFormatMagic = 0x12345678
	binary.LittleEndian.PutUint32(header, uint32(customFormatMagic))
	binary.LittleEndian.PutUint32(header[4:], uint32(len(data)))
}
