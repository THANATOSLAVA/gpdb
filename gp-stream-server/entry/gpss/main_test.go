/*
	this file is for end to end test with coverage file

*/
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"

	"github.com/pivotal/gp-stream-server/cmd"
)

type gpssArg []string

func (i *gpssArg) String() string {
	return fmt.Sprint(*i)
}

func (i *gpssArg) Set(value string) error {
	for _, arg := range strings.Split(value, ",") {
		*i = append(*i, arg)
	}
	return nil
}

var configs gpssArg

func init() {
	flag.Var(&configs, cmd.TestFlagGpss, "")
}

// TestGpss here is to build binary.test for end to end test with coverage
func TestGpss(t *testing.T) {
	os.Args = []string{"gpss"}
	os.Args = append(os.Args, configs...)
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, syscall.SIGUSR1)
	go func() {
		sig := <-sigChannel
		switch sig {
		case syscall.SIGUSR1:
			stopFunc := <-cmd.GpssStop
			stopFunc()
		default:
		}
	}()
	cmd.ExecuteGpssCmd(true)
}
