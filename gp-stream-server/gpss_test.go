package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	//"github.com/pivotal/gp-stream-server/kafkaload"
	"os/signal"
	"syscall"
)

var stopchan = make(chan int)

func handleSignal() {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, os.Interrupt, syscall.SIGUSR1)
	go func() {
		sig := <-sigChannel
		switch sig {
		case syscall.SIGUSR1:
			stopchan <- 1
		default:
		}
	}()
}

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

	flag.Var(&configs, "gpss-args", "")
}

func TestEntry(t *testing.T) {

	os.Args = []string{"gpss"}
	os.Args = append(os.Args, configs...)
	handleSignal()
	go main()
	for {
		select {
		default:
		case <-stopchan:
			return
		}
	}
}
