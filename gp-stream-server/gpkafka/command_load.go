package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/spf13/cobra"
)

var LoadCmd = &cobra.Command{
	Use:   "load [config file]",
	Short: "Load data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("load needs one config file for command")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		var gpssProcess *os.Process
		defer func() {
			if gpssProcess != nil {
				gpssProcess.Kill()
			}
			gplog.Debug("gpkafka load exit")
		}()
		setup()
		gpssProcess = startGpss()
		if gpssProcess == nil {
			gplog.Fatal(errors.New("gpss address is already in use"), "")
		}
		submitCmd := []string{"submit", args[0], "--id-only"}
		submitCmd = append(submitCmd, gpkafkaFlag...)
		output, err := runGpsscliCommand(submitCmd)
		gplog.FatalOnError(err, "Submit job fail:" + output)

		jobID := output
		startCmd := []string{"start", jobID}
		if qeof {
			startCmd = append(startCmd, "--quit-at-eof")
		}
		if forceResetEarliest {
			startCmd = append(startCmd, "--force-reset-earliest")
		}
		if forceResetLatest {
			startCmd = append(startCmd, "--force-reset-latest")
		}
		startCmd = append(startCmd, gpkafkaFlag...)
		output, err = runGpsscliCommand(startCmd)
		gplog.FatalOnError(err, "start job fail:" + output)
		handleSignal(jobID)
		pidFile := fmt.Sprintf("/tmp/gpkafka.%d", os.Getpid())
		_, err = os.OpenFile(pidFile, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0666)
		gplog.FatalOnError(err, "failed to create pid file")
		defer os.Remove(pidFile)
		//print progress until job done
		err = showProgress(jobID)
		if !receiveSigInt {
			gplog.FatalOnError(err, "show job progress fail")
		}
		output, err = runGpsscliCommand([]string{"wait", jobID})
		gplog.Debug("gpkafka wait output: %s", output)
		gplog.FatalOnError(err, "wait job fail:" + output)
	},
}

func init() {
	LoadCmd.PersistentFlags().BoolVar(&qeof, "quit-at-eof", false, "gpkafka load will quit after reading kafka EOF")
	LoadCmd.PersistentFlags().BoolVar(&forceResetEarliest, "force-reset-earliest", false, "gpkafka load will continue to load from earliest available message")
	LoadCmd.PersistentFlags().BoolVar(&forceResetLatest, "force-reset-latest", false, "gpkafka load will continue to load from new messages")
}

func startGpss() *os.Process {
	addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
	//Make sure no gpss is running and the port is available
	conn, err := net.Dial("tcp", addr)
	if err == nil {
		conn.Close()
		gplog.Debug("%s is already in use", addr)
		return nil
	}
	gpssCmd := exec.Command("gpss")
	gpssCmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	err = gpssCmd.Start()
	gplog.FatalOnError(err, fmt.Sprintf("Fail to run gpss"))
	//wait until gpss is listening on port
	for {
		conn, err = net.Dial("tcp", addr)
		if err == nil {
			conn.Close()
			break
		}
	}
	gplog.Debug("start gpss done, pid: %v", gpssCmd.Process.Pid)
	return gpssCmd.Process
}

func runGpsscliCommand(args []string) (string, error) {
	command := exec.Command("gpsscli", args...)
	command.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	output, err := command.CombinedOutput()
	gplog.Debug(string(output))
	return string(output), err
}

func showProgress(jobID string) error {
	command := exec.Command("gpsscli", "progress", jobID)
	command.Stdout = os.Stdout
	err := command.Run()
	return err
}

func handleSignal(jobID string) {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, os.Interrupt, syscall.SIGINT)
	go func() {
		sig := <-sigChannel
		switch sig {
		case syscall.SIGINT:
			gplog.Info("receive sig %v, waiting for job %s done", sig, jobID)
			receiveSigInt = true
			runGpsscliCommand([]string{"stop", jobID})
		default:
			gplog.Info("ingore sig %v", sig)
		}
	}()
}
