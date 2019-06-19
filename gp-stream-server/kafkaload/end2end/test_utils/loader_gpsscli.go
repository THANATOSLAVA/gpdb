package utils

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os/exec"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"

	. "github.com/onsi/ginkgo"
)

type GpsscliLoader struct {
}

type GpsscliController struct {
	command *exec.Cmd
	output  bytes.Buffer
	jobid   string
}

func (ctrl *GpsscliController) JobID() string {
	return ctrl.jobid
}

func (ctrl *GpsscliController) StartResult() (string, error) {
	err := ctrl.command.Wait()
	return ctrl.output.String(), err
}

func (ctrl *GpsscliController) Wait() (string, error) {
	result, err := KafkaStopEOF(ctrl.jobid)
	ctrl.command.Wait()
	return result, err
}

func loadArgs(config string, args []string) (string, error) {
	loadCmd := []string{"load", config}
	loadCmd = append(loadCmd, args...)
	return KafkaCommandArgs(loadCmd)
}

func (loader GpsscliLoader) KafkaLoaderEndEOF(config string, opts ...KafkaLoaderOption) (string, error) {
	var options options
	options.args = []string{"load", config, "--quit-at-eof"}
	for _, opt := range opts {
		opt(&options)
	}
	return KafkaCommandArgs(options.args)
}

func NewID() string {
	buffer := make([]byte, 16)
	n, err := rand.Read(buffer)
	gplog.FatalOnError(err)
	if n != 16 {
		gplog.Fatal(errors.Errorf("Can't generate ID"), "")
	}
	return hex.EncodeToString(buffer)
}

func (loader *GpsscliLoader) KafkaLoader(config string, opts ...KafkaLoaderOption) KafkaLoaderControler {
	jobID := NewID()
	var options options
	options.args = []string{"load", "--name", jobID, config}
	for _, opt := range opts {
		opt(&options)
	}
	ctrl := &GpsscliController{
		jobid: jobID,
	}
	command := exec.Command(GetCliPath(), options.args...)
	command.Stdout = &ctrl.output
	command.Stderr = &ctrl.output
	ctrl.command = command
	err := command.Start()
	if err != nil {
		Fail(err.Error())
	}

	err = WaitForJobStarted(jobID)
	if err != nil {
		Fail(err.Error())
	}

	return ctrl
}
