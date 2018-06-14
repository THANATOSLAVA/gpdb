// +build gpkafkaload

package main

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/kafkaload"
	"github.com/pkg/errors"
	flag "github.com/spf13/pflag"
)

func initializeLogger() {
	gplog.InitializeLogging("gpkafkaload", "")
	gplog.SetLogPrefixFunc(kafkaload.GPKafkaLogPrefix)
}

func initializeGlobal() {
	kafkaload.GPKafkaloadPrefix = "gpkafkaload"
}

func setup() {
	initializeLogger()
	initializeGlobal()
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
	}

	kafkaload.ErrCode = gplog.GetErrorCode()
}

func main() {
	entry()
	os.Exit(kafkaload.ErrCode)
}

func entry() {
	defer tearDown()
	setup()
	//FIXME：when usging exec.Command to execute the gpkafkaload in background with '&', the os.Args length is 3

	var quitAtEOF bool
	flag.BoolVar(&quitAtEOF, "quit-at-eof", false, "gpkafkaload will quit after reading kafka EOF")
	flag.Parse()
	if len(flag.Args()) != 1 {
		gplog.Fatal(errors.Errorf("Usage: \"kafkaloader <config file>\"\n"), "")
	}
	configFile := flag.Args()[0]
	config := kafkaload.ParseConfig(configFile)

	// Start a job
	job := kafkaload.NewJob(config, quitAtEOF)
	job.Start()
}
