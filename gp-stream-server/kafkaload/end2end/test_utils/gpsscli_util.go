package utils

import (
	"fmt"
	"io"
	"os/exec"
	"path"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo"
	gpss "github.com/pivotal/gp-stream-server"
)

func GetCliPath() string {
	return path.Join(ProjectPath, "gpsscli")
}

func isPanicOutput(output []byte) bool {
	ok, _ := regexp.Match("(?m)^panic: ", output)
	return ok
}

func getExitCode(output []byte) int {
	reg, _ := regexp.Compile("kafkaload.ErrCode: [0-9]")
	str := reg.FindString(string(output))

	var code int
	_, _ = fmt.Sscanf(str, "kafkaload.ErrCode: %d", &code)
	return code
}

func gpsscliArgs(config string, args []string) (string, error) {
	gpss.Glogger.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	gpss.Glogger.Debug("gpsscli args: %v", args)
	var cliArgs, submitArgs, startArgs []string
	cliArgs = append(cliArgs, "--gpss-host", GpssHost)
	index, nargs := 0, len(args)
	for index < nargs {
		switch args[index] {
		case "--name":
			submitArgs = append(submitArgs, args[index])
			//append arg of --name flag
			index++
			if index >= nargs {
				Fail("invalid gpsscli name flag")
			}
			submitArgs = append(submitArgs, args[index])
		case "--no-check-ca":
			cliArgs = append(cliArgs, args[index])
		case "--config":
			cliArgs = append(cliArgs, args[index])
			//append arg of --name flag
			index++
			if index >= nargs {
				Fail("invalid gpsscli config flag")
			}
			cliArgs = append(cliArgs, args[index])
		case "-p":
			submitArgs = append(submitArgs, args[index])
			index++
			if index >= nargs {
				Fail("invalid gpsscli property flag")
			}
			submitArgs = append(submitArgs, args[index])
		default:
			startArgs = append(startArgs, args[index])
		}
		index++
	}
	output, jobID, err := KafkaSubmit(config, append(cliArgs, submitArgs...)...)
	if err != nil {
		return output, err
	}
	startCmd := []string{"start", jobID}
	startCmd = append(startCmd, append(cliArgs, startArgs...)...)
	output, err = KafkaCommandArgs(startCmd)
	if err != nil {
		return output, err
	}
	for _, arg := range startArgs {
		if strings.Contains(arg, "--quit-at-eof") {
			output, err = KafkaCommandArgs(append([]string{"wait", jobID}, cliArgs...))
		}
	}
	return output, err
}

func KafkaCommandArgs(args []string) (string, error) {
	command := exec.Command(GetCliPath(), args...)
	output, err := command.CombinedOutput()
	gpss.Glogger.Debug(string(output))
	if isPanicOutput(output) {
		Fail("gpsscli panic")
	}
	if err != nil {
		gpss.Glogger.Debug("gpsscli runs failed. err: %v, output: %s", err, string(output))
	}
	exitCode := getExitCode(output)
	if exitCode != 0 {
		gpss.Glogger.Debug("gpsscli exitCode: %d", exitCode)
		err = fmt.Errorf("exitCode: %d", exitCode)
	}
	return string(output), err
}

func GetJobIDFromLog(output string) string {
	logPrefix := "JobID: "
	reg, _ := regexp.Compile(fmt.Sprintf("%s([0-9a-fA-F]*)", logPrefix))
	index := reg.FindStringIndex(output)
	if index == nil {
		gpss.Glogger.Info("Can't get JobID from log: %s", output)
		return ""
	}
	return output[index[0]+len(logPrefix) : index[1]]
}

func GetJobNameFromLog(output string) string {
	logPrefix := "JobName: "
	reg, _ := regexp.Compile(fmt.Sprintf("%s([1-9A-Za-z_]*)", logPrefix))
	matches := reg.FindStringSubmatch(output)
	if len(matches) != 2 {
		gpss.Glogger.Info("Can't get JobName from log: %s", output)
		return ""
	}
	return matches[1]
}

func KafkaGetStatus(jobID string) (string, error) {
	return KafkaCommandArgs([]string{"status", jobID})
}

func KafkaSubmit(config string, args ...string) (string, string, error) {
	output, err := KafkaCommandArgs(append([]string{"submit", config}, args...))
	jobID := GetJobIDFromLog(string(output))
	return output, jobID, err
}

func KafkaStart(jobID string) (string, error) {
	return KafkaCommandArgs([]string{"start", jobID})
}

func KafkaStop(jobID string) (string, error) {
	return KafkaCommandArgs([]string{"stop", jobID})
}

func KafkaStopEOF(jobID string) (string, error) {
	return KafkaCommandArgs([]string{"stop", jobID})
}

func KafkaHistory(config string, mode string) (string, error) {
	gpss.Glogger.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	command := exec.Command(GetCliPath(), "history",
		"--show-commit-history",
		mode,
		config)
	output, err := command.CombinedOutput()
	if err != nil {
		gpss.Glogger.Debug(fmt.Sprintf("gpsscli history failed:%s", err))
		Fail("gpsscli history failed")
	}
	return string(output), err
}

func KafkaVersion() (string, error) {
	gpss.Glogger.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	command := exec.Command(GetCliPath(), "--version")
	output, err := command.CombinedOutput()
	if err != nil {
		gpss.Glogger.Debug(fmt.Sprintf("gpkafka version failed:%s", err))
		Fail("gpkafka version failed")
	}
	return string(output), err
}

func KafkaProgress(jobID string, enablePartition bool) (*exec.Cmd, io.Reader) {
	var command *exec.Cmd
	if enablePartition {
		command = exec.Command(GetCliPath(), "progress", "--partition", jobID)
	} else {
		command = exec.Command(GetCliPath(), "progress", jobID)
	}
	stdout, _ := command.StdoutPipe()
	if err := command.Start(); err != nil {
		Fail("fail to start command progress")
	}
	return command, stdout
}

func KafkaRemove(jobID ...string) (string, error) {
	args := append([]string{"remove"}, jobID...)
	return KafkaCommandArgs(args)
}

func KafkaWait(jobID string) (string, error) {
	return KafkaCommandArgs([]string{"wait", jobID})
}

func KafkaStartEOF(jobID string) (string, error) {
	return KafkaCommandArgs([]string{"start", "--quit-at-eof", jobID})
}
