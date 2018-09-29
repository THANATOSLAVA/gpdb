// +build gpkafkaload

package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/pivotal/gp-stream-server/kafkaload"
)

type loaderArg []string

func (i *loaderArg) String() string {
	return fmt.Sprint(*i)
}

func (i *loaderArg) Set(value string) error {
	for _, arg := range strings.Split(value, ",") {
		*i = append(*i, arg)
	}
	return nil
}

var configs loaderArg

func init() {

	flag.Var(&configs, "kafka-args", "")
}

func TestEntry(t *testing.T) {

	os.Args = []string{"gpkafkaload"}
	os.Args = append(os.Args, configs...)
	entry()
	fmt.Printf("kafkaload.ErrCode: %v\n", kafkaload.ErrCode)
	if kafkaload.ErrCode != 0 {
		t.Fail()
	}
}
