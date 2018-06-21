// +build gpkafkaload

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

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
	kafkaload.ReceiveSigInt = false
}

func setup() {
	initializeLogger()
	initializeGlobal()
}

func handleSignal(job *kafkaload.Job) {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, os.Interrupt, syscall.SIGINT)
	go func() {
		sig := <-sigChannel
		switch sig {
		case syscall.SIGINT:
			gplog.Info("receive sig %v", sig)
			kafkaload.ReceiveSigInt = true
			job.Flow.Abort()
		default:
			gplog.Info("ingore sig %v", sig)
		}
	}()
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
	}
	if kafkaload.ReceiveSigInt {
		gplog.Info("Operation is interrupted by user, exit")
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
	handleSignal(job)
	pidFile := fmt.Sprintf("/tmp/gpkafka.%d", os.Getpid())
	_, err := os.OpenFile(pidFile, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0666)
	gplog.FatalOnError(err, "failed to create pid file")
	defer os.Remove(pidFile)
	job.Start()
}
