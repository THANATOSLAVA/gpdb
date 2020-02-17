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

// Where is the usage of this func
func (i *gpssArg) String() string {
	return fmt.Sprint(*i)
}

// Where is the usage of this func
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

var stopchan = make(chan struct{})

func handleSignal() {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, syscall.SIGUSR1)
	go func() {
		sig := <-sigChannel
		fmt.Println("signal")
		switch sig {
		case syscall.SIGUSR1:
			stopchan <- struct{}{}
		default:
		}
	}()
}

// TestGpss here is to build binary.test for end to end test with coverage
func TestGpss(t *testing.T) {
	handleSignal()
	os.Args = []string{"gpss"}
	os.Args = append(os.Args, configs...)
	go cmd.ExecuteGpssCmd()
	<-stopchan
	fmt.Println("finished")
}
