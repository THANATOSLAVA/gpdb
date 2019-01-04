package utils

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
)

type GpsscliLoader struct {
}

func loadArgs(config string, args []string) (string, error) {
	loadCmd := []string{"load", config}
	loadCmd = append(loadCmd, args...)
	return KafkaCommandArgs(loadCmd)
}

func (loader GpsscliLoader) KafkaLoaderEndEOF(config string) (string, error) {
	return loadArgs(config, []string{"--quit-at-eof"})
}

func (loader GpsscliLoader) KafkaLoaderEndEOFVerbose(config string) (string, error) {
	return loadArgs(config, []string{"--quit-at-eof", "--verbose"})
}
func (loader GpsscliLoader) KafkaLoaderForceEarliestEndEOF(config string) (string, error) {
	return loadArgs(config, []string{"--quit-at-eof", "--force-reset-earliest"})
}

func (loader GpsscliLoader) KafkaLoaderForceLatestEndEOF(config string) (string, error) {
	return loadArgs(config, []string{"--quit-at-eof", "--force-reset-latest"})
}

func (loader GpsscliLoader) KafkaLoaderNoReuseEOF(config string) (string, error) {
	return loadArgs(config, []string{"--quit-at-eof", "--no-reuse"})
}

//load without --quit-at-eof

func NewID() string {
	buffer := make([]byte, 16)
	n, err := rand.Read(buffer)
	gplog.FatalOnError(err)
	if n != 16 {
		gplog.Fatal(errors.Errorf("Can't generate ID"), "")
	}
	return hex.EncodeToString(buffer)
}

func (loader GpsscliLoader) KafkaLoader(config string) (string, string, error) {
	jobID := NewID()
	var output string
	var err error
	//TODO: start gpsscli load and then call wait the job to finish
	//Refactor to future model
	go func() {
		output, err = loadArgs(config, []string{"--name", jobID})
	}()
	time.Sleep(time.Second)
	return output, jobID, err
}

func (loader GpsscliLoader) KafkaLoaderVerbose(config string) (string, string, error) {
	jobID := NewID()
	var output string
	var err error
	go func() {
		output, err = loadArgs(config, []string{"--verbose", "--name", jobID})
	}()
	time.Sleep(time.Second)
	return output, jobID, err
}

func (loader GpsscliLoader) KafkaLoaderForceEarliest(config string) (string, string, error) {
	jobID := NewID()
	var output string
	var err error
	go func() {
		output, err = loadArgs(config, []string{"--force-reset-earliest", "--name", jobID})
	}()
	time.Sleep(time.Second)
	return output, jobID, err
}

func (loader GpsscliLoader) KafkaLoaderForceLatest(config string) (string, string, error) {
	jobID := NewID()
	var output string
	var err error
	go func() {
		output, err = loadArgs(config, []string{"--force-reset-latest", "--name", jobID})
	}()
	time.Sleep(time.Second)
	return output, jobID, err
}

func (loader GpsscliLoader) KafkaLoaderDebug(config string, port string) (string, string, error) {
	jobID := NewID()
	var output string
	var err error
	go func() {
		output, err = loadArgs(config, []string{"--debug-port", port, "--name", jobID})
	}()
	time.Sleep(time.Second)
	return output, jobID, err
}
