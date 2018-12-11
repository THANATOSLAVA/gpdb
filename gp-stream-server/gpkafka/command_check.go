package main

import (
	"os"
	"os/exec"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

var checkHistoryMode string

var CheckCmd = &cobra.Command{
	Use:   "check [config file]",
	Short: "check gpkafka history",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("check needs one config file for command")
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
		gpssProcess = startGpss([]string{})
		if gpssProcess == nil {
			gplog.Fatal(errors.New("gpss address is already in use"), "")
		}
		checkCmd := []string{"history", args[0], "--show-commit-history", checkHistoryMode}
		checkCmd = append(checkCmd, gpkafkaFlag...)
		command := exec.Command("gpsscli", checkCmd...)
		command.Stdout = os.Stdout
		err := command.Run()
		gplog.FatalOnError(err, "check job history fail")
	},
}

func init() {
	CheckCmd.PersistentFlags().StringVar(&checkHistoryMode, "show-commit-history", "latest",
		"all: print all commit history\nlatest: print commit history of last batch\n")
}
