// +build gpss

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/greenplum-db/gpss/server"
	"github.com/greenplum-db/gpss/server/controller"
	"github.com/greenplum-db/gpss/utils/gpfdist"

	_ "net/http/pprof"
)

var header string

func gpssLogPrefix(level string) string {
	logTimestamp := operating.System.Now().Format("20060102:15:04:05.000")
	frameCount := 3
	_, file, line, ok := runtime.Caller(frameCount)

	if ok {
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

func main() {
	defer tearDown()
	setup()

	configFile := ""
	if len(os.Args) > 1 {
		configFile = os.Args[1]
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

func ProtobufHeaderLength() int {
	return 8
}

func ProtobufHeader(data []byte, header []byte) {
	var customFormatMagic = 0x12345678
	binary.LittleEndian.PutUint32(header, uint32(customFormatMagic))
	binary.LittleEndian.PutUint32(header[4:], uint32(len(data)))
}
