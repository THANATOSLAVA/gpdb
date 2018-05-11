// +build gpss

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"runtime"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/greenplum-db/gpss/server/controller"
	"github.com/greenplum-db/gpss/utils/gpfdist"

	_ "net/http/pprof"
)

func getConfig(file string) (*controller.Config, error) {
	c := &controller.Config{
		ListenAddress: controller.ListenConfig{
			Host: "",
			Port: 5000,
		},
		Gpfdist: controller.GpfdistConfig{
			Port: 5001,
		},
	}
	if file == "" {
		return c, nil
	}
	content, err := ioutil.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(content, c); err != nil {
		return nil, err
	}
	if !c.Validate() {
		return nil, fmt.Errorf("invalid config")
	}
	return c, nil
}

func parseConfig(conf *controller.Config) error {
	if conf.Gpfdist.Host == "" {
		hostname, err := os.Hostname()
		if err != nil {
			return err
		}
		controller.GpfdistAddress = fmt.Sprintf("%s:%d", hostname, conf.Gpfdist.Port)
	} else {
		controller.GpfdistAddress = fmt.Sprintf("%s:%d", conf.Gpfdist.Host, conf.Gpfdist.Port)
	}
	if conf.Gpfdist.Encryption.CertFile != "" && conf.Gpfdist.Encryption.KeyFile != "" {
		controller.GpfdistEncrypted = true
	}
	return nil
}

func gpssLogPrefix(level string) string {
	logTimestamp := operating.System.Now().Format("20060102:15:04:05")
	frameCount := 3
	_, file, line, ok := runtime.Caller(frameCount)

	if ok {
		for file[len(file)-8:] == "gplog.go" {
			// Skip this frame if it's still in gplog library.
			// We want the first frame that calls gplog functions.
			frameCount++
			_, file, line, ok = runtime.Caller(frameCount)
		}
		return fmt.Sprintf("%s %s %s:%v: ", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpss"), level), file, line)
	} else {
		return fmt.Sprintf("%s %s", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpss"), level))
	}
}

func initializeLogger() {
	gplog.InitializeLogging("gpss", "")
	gplog.SetLogPrefixFunc(gpssLogPrefix)
}

func setup() {
	initializeLogger()
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v", err)
	}
	errorCode := gplog.GetErrorCode()
	os.Exit(errorCode)
}

func main() {
	defer tearDown()
	setup()

	argc := len(os.Args)
	var conf *controller.Config
	var err error
	if argc == 1 {
		conf, err = getConfig("")
	} else {
		conf, err = getConfig(os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
	err = parseConfig(conf)
	if err != nil {
		log.Fatalf("parse config error: %v", err.Error())
	}

	if controller.GpfdistEncrypted {
		server := gpfdist.GpfdistServer{
			ChannelMap:          controller.GetSessionManager(),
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
			ChannelMap:          controller.GetSessionManager(),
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
