package utils

import (
	"bytes"
	"os/exec"

	. "github.com/onsi/ginkgo"
	"github.com/pivotal/gp-stream-server/server/job"
)

type GpsscliLoader struct {
}

type GpsscliController struct {
	command *exec.Cmd
	output  bytes.Buffer
	jobid   string
	jobName string
}

func (ctrl *GpsscliController) JobID() string {
	return ctrl.jobid
}

func (ctrl *GpsscliController) JobName() string {
	return ctrl.jobName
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

func (loader *GpsscliLoader) KafkaLoader(config string, opts ...KafkaLoaderOption) KafkaLoaderControler {
	jobID := job.NewJobID()
	var options options
	options.args = []string{"load", "--name", jobID, config}
	for _, opt := range opts {
		opt(&options)
	}
	ctrl := &GpsscliController{
		jobid: jobID,
		jobName: jobID,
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
