/*
this file is for end to end test with coverage file
*/
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/pivotal/gp-stream-server/cmd"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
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
	flag.Var(&configs, cmdcommon.TestFlagGpss, "")
}

// TestGpss here is to build binary.test for end to end test with coverage
func TestGpss(t *testing.T) {
	os.Args = []string{"gpss"}
	os.Args = append(os.Args, configs...)
	cmd.ExecuteGpssCmd()
}
